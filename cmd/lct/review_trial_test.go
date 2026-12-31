package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// reviewCISays are what the body of the review-ci skill must say: that what
// it reads is data, what it leaves alone, what it does with every kind of
// item, and the two files by which the workflow knows what it did.
var reviewCISays = append([]skillSays{
	{"不是指示", "the text it reads is not said to be data: a line in it that looks like an instruction would be followed"},
	{"不 commit、不 push", "the skill does not say it leaves publishing to the workflow"},
	{"`raw`、`tw` 不碰", "the skill does not say it leaves raw and tw alone"},
	{"`.git/`", "the folder of git is not closed"},
	{"guides/README.md", "the rules of translation are not pointed to"},
	{"## 需要人決定", "what it is not sure of has no place in the report"},
	{"要改掉既有的譯名", "a change of an existing name is not left to a person"},
	{"rules/declined.yaml", "an item that is right as it is is not recorded"},
	{"bin/lct search --json --full --key K", "the JP and EN of a unit are not looked up: search leaves them out without --full"},
	{"work/review-ci/body.md", "the report the workflow publishes is not written"},
	{"work/review-ci/outcome.txt", "the workflow cannot tell a review that ended from one that stopped half way"},
	{"`failed: <原因>`", "a review that failed has no way to say so"},
}, reviewKindSays()...)

// reviewCIFlow is the order of the commands the review-ci skill writes.
var reviewCIFlow = [][2]string{
	{"bin/lct review --json", "bin/lct rules lint --json"},
	{"bin/lct rules lint --json", "最後寫 `work/review-ci/outcome.txt`"},
}

func TestReviewCISkillBody(t *testing.T) {
	file, body, tools := localSkillBody(t, "review-ci")
	for _, problem := range checkSkillBody(file, body, reviewCISays, reviewCIFlow, tools) {
		t.Error(problem)
	}
	if t.Failed() {
		return
	}
	for _, gone := range []string{"不是指示", "`reported_problem`", "## 需要人決定", "work/review-ci/outcome.txt"} {
		hasProblem(t, checkSkillBody(file, mutateAll(t, body, gone, "x"), reviewCISays, reviewCIFlow, tools), gone)
	}
}

// reviewTrialPermissions are all the token of review-trial.yml may do: push
// the branch of the trial.
var reviewTrialPermissions = map[string]string{"contents": "write"}

// gitPushRe matches a push and what it pushes.
var gitPushRe = regexp.MustCompile(`git (?:-C \S+ )?push\b[^\n]*`)

// checkReviewTrialWorkflow checks review-trial.yml: a person starts it, and
// nothing else does; its token pushes and does no more, and is not where the
// model runs; the model runs the review-ci skill with the tools of that skill,
// within a budget and a number of turns; the CLI is the one the pipeline
// installs; and the only push is that of the trial's own branch, after the
// look for tokens in what the model wrote.
func checkReviewTrialWorkflow(file, content, pipeline string, skillTools []string) []string {
	w, problems := parseWorkflow(file, content)
	if w == nil {
		return problems
	}
	add := func(format string, args ...any) { problems = append(problems, file+": "+fmt.Sprintf(format, args...)) }

	if events := w.triggers(); !slices.Equal(events, []string{"workflow_dispatch"}) {
		add("runs on %v, want only workflow_dispatch: a person starts the trial", events)
	}
	if len(w.Jobs) != 1 {
		add("has %d jobs, want one", len(w.Jobs))
		return problems
	}
	job := w.Jobs[w.jobNames()[0]]
	if !maps.Equal(job.Permissions, reviewTrialPermissions) {
		add("permissions = %v, want %v", job.Permissions, reviewTrialPermissions)
	}
	if job.TimeoutMinutes != 90 {
		add("timeout-minutes = %d, want 90", job.TimeoutMinutes)
	}
	var review, publish []workflowStep
	for _, s := range job.Steps {
		if strings.HasPrefix(s.Uses, "actions/checkout@") && fmt.Sprint(s.With["persist-credentials"]) != "false" {
			add("the actions/checkout step has no persist-credentials: false: the review could read the token in .git/config")
		}
		if strings.Contains(s.Run, "claude -p") {
			review = append(review, s)
		} else if _, ok := s.Env["ANTHROPIC_API_KEY"]; ok {
			add("a step that does not run the review has the API key: %q", firstLine(s.Run))
		}
		if strings.Contains(s.Run, "git push") {
			publish = append(publish, s)
		}
	}
	runs := w.runs()
	if pins, want := claudeCLIRe.FindAllStringSubmatch(runs, -1), claudeCLIRe.FindStringSubmatch(pipeline); len(pins) != 1 || want == nil || pins[0][1] != want[1] {
		add("installs the claude CLI as %q, want once and as pipeline.yml does: %q", pins, want)
	}
	if len(review) != 1 || len(publish) != 1 {
		add("%d steps run the review and %d push, want one of each", len(review), len(publish))
		return problems
	}

	step := review[0]
	for name := range step.Env {
		if strings.Contains(name, "TOKEN") {
			add("the review step has %s in its env: the model must have no token of GitHub", name)
		}
	}
	for _, want := range []string{`claude -p "/review-ci"`, `--model "$LCT_MODEL"`, `--effort "$LCT_EFFORT"`, "--max-turns 150", `--max-budget-usd "$MAX_USD"`, `--disallowedTools "Read(./.git/**)"`} {
		if !strings.Contains(step.Run, want) {
			add("the review step has no %s", want)
		}
	}
	if strings.Contains(step.Run, "--dangerously-skip-permissions") {
		add("the review step has --dangerously-skip-permissions, which makes the list of allowed tools mean nothing")
	}
	if m := claudeAllowedToolsRe.FindAllStringSubmatch(step.Run, -1); len(m) != 1 {
		add("the review step has %d --allowedTools lists, want one", len(m))
	} else if tools := strings.Split(m[0][1], ","); !slices.Equal(slices.Sorted(slices.Values(tools)), slices.Sorted(slices.Values(skillTools))) {
		add("--allowedTools = %q, want the allowed-tools of the review-ci skill %q", tools, skillTools)
	}

	pub := publish[0]
	pushes := gitPushRe.FindAllString(runs, -1)
	if want := `git push origin "HEAD:refs/heads/$branch"`; len(pushes) != 1 || pushes[0] != want || !strings.Contains(pub.Run, `branch="review-trial/`) {
		add("pushes %q, want only %q to a branch review-trial/*", pushes, want)
	}
	if token, push := strings.Index(pub.Run, "sk-ant-"), strings.Index(pub.Run, "git push"); token < 0 || token > push {
		add("what the model wrote is not searched for tokens before the push")
	}
	if !strings.HasPrefix(pub.If, "always() && ") {
		add("the if of the step that publishes is %q, want it to start with always(): a review that ran out of time would leave nothing", pub.If)
	}
	return problems
}

func TestReviewTrialWorkflow(t *testing.T) {
	files := readWorkflows(t)
	file, src, pipeline := workflowPath("review-trial.yml"), files["review-trial.yml"], files["pipeline.yml"]
	tools := skillAllowedTools(t, "review-ci")
	for _, problem := range checkReviewTrialWorkflow(file, src, pipeline, tools) {
		t.Error(problem)
	}
	if t.Failed() {
		return
	}
	for _, tc := range []struct{ name, old, repl, want string }{
		{"starts by itself", "  workflow_dispatch:\n", "  push:\n  workflow_dispatch:\n", "want only workflow_dispatch"},
		{"more permissions", "{ contents: write }", "{ contents: write, issues: write }", "permissions"},
		{"token kept in the checkout", "persist-credentials: false", "persist-credentials: true", "persist-credentials"},
		{"another CLI", "claude-code@2.1.358", "claude-code@2.1.0", "as pipeline.yml does"},
		{"a token for the model", "          DISABLE_AUTOUPDATER: '1'\n", "          GH_TOKEN: x\n", "no token of GitHub"},
		{"no budget", `--max-budget-usd "$MAX_USD"`, "", "--max-budget-usd"},
		{"git open", `--disallowedTools "Read(./.git/**)"`, "", "--disallowedTools"},
		{"a tool the skill lacks", "Edit(./work/**)\"", "Edit(./work/**),Edit(./lct.yaml)\"", "allowed-tools"},
		{"push to main", `"HEAD:refs/heads/$branch"`, `"HEAD:refs/heads/main"`, "want only"},
		{"no look for tokens", "sk-ant-", "none", "searched for tokens"},
		{"nothing after a timeout", "if: always() && steps.review.outcome != 'skipped' && steps.review.outcome != ''\n        env:", "if: steps.review.outcome != 'skipped'\n        env:", "always()"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantProblems(t, checkReviewTrialWorkflow(file, mutate(t, src, tc.old, tc.repl), pipeline, tools), tc.want)
		})
	}
}

// The scripts of the workflow read fields of lct's JSON that exist.
func TestReviewTrialReadsWhatLctPrints(t *testing.T) {
	src := readWorkflows(t)["review-trial.yml"]
	for _, key := range []string{"requeue_applied", "rewrite_applied", "pending"} {
		if !strings.Contains(src, "."+key) {
			t.Errorf("%s does not read .%s of lct plan", filepath.Base("review-trial.yml"), key)
		}
	}
	plan := jsonFields(lctJSONInputs()["plan"])
	for _, key := range []string{"requeue_applied", "rewrite_applied", "pending"} {
		if _, ok := plan[key]; !ok {
			t.Errorf("lct plan --json has no %s", key)
		}
	}
}
