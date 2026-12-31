package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// checkStoryCheckWorkflow checks story-check.yml, which spends money and
// pushes: a person starts it, and nothing else does; only the step that
// compares has the API key, and it has no GitHub token; the CLI is the one
// the pipeline installs; and the only push is that of a branch story-check/*,
// after the look for tokens in what the model wrote.
func checkStoryCheckWorkflow(file, content, pipeline string) []string {
	w, problems := parseWorkflow(file, content)
	if w == nil {
		return problems
	}
	add := func(format string, args ...any) { problems = append(problems, file+": "+fmt.Sprintf(format, args...)) }

	if events := w.triggers(); !slices.Equal(events, []string{"workflow_dispatch"}) {
		add("runs on %v, want only workflow_dispatch: a person starts the comparison", events)
	}
	for _, name := range w.jobNames() {
		if p := w.Jobs[name].Permissions; !maps.Equal(p, map[string]string{"contents": "write"}) {
			add("permissions = %v, want contents: write", p)
		}
	}
	for _, s := range w.steps() {
		if strings.HasPrefix(s.Uses, "actions/checkout@") && fmt.Sprint(s.With["persist-credentials"]) != "false" {
			add("the actions/checkout step has no persist-credentials: false")
		}
		compares := strings.Contains(s.Run, "story_check.py")
		if _, ok := s.Env["ANTHROPIC_API_KEY"]; ok != compares {
			add("the API key is in the environment of the wrong step: %q", firstLine(s.Run))
		}
		if _, ok := s.Env["GH_TOKEN"]; ok && compares {
			add("the step that compares has a GitHub token")
		}
		if compares && !strings.Contains(s.Run, `--max-usd "$MAX_USD"`) {
			add("the comparison has no budget")
		}
		if push := strings.Index(s.Run, "git push"); push >= 0 {
			if token := strings.Index(s.Run, "sk-ant-"); token < 0 || token > push {
				add("what the model wrote is not searched for tokens before the push")
			}
		}
	}
	runs := w.runs()
	if pins, want := claudeCLIRe.FindAllStringSubmatch(runs, -1), claudeCLIRe.FindStringSubmatch(pipeline); len(pins) != 1 || want == nil || pins[0][1] != want[1] {
		add("installs the claude CLI as %q, want once and as pipeline.yml does: %q", pins, want)
	}
	if pushes := gitPushRe.FindAllString(runs, -1); !slices.Equal(pushes, []string{`git push origin "HEAD:refs/heads/$branch"`}) || !strings.Contains(runs, `branch="story-check/`) {
		add("pushes %q, want only a branch story-check/*", pushes)
	}
	return problems
}

func TestStoryCheckWorkflow(t *testing.T) {
	files := readWorkflows(t)
	file, src, pipeline := workflowPath("story-check.yml"), files["story-check.yml"], files["pipeline.yml"]
	for _, problem := range checkStoryCheckWorkflow(file, src, pipeline) {
		t.Error(problem)
	}
	if t.Failed() {
		return
	}
	for _, tc := range []struct{ name, old, repl, want string }{
		{"starts by itself", "  workflow_dispatch:\n", "  push:\n  workflow_dispatch:\n", "want only workflow_dispatch"},
		{"token kept in the checkout", "persist-credentials: false", "persist-credentials: true", "persist-credentials"},
		{"another CLI", "claude-code@2.1.358", "claude-code@2.1.0", "as pipeline.yml does"},
		{"a token for the model", "          DISABLE_AUTOUPDATER: '1'\n", "          GH_TOKEN: x\n", "GitHub token"},
		{"no budget", `--max-usd "$MAX_USD"`, "", "budget"},
		{"push to main", `"HEAD:refs/heads/$branch"`, `"HEAD:refs/heads/main"`, "want only"},
		{"no look for tokens", "sk-ant-", "none", "searched for tokens"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantProblems(t, checkStoryCheckWorkflow(file, mutate(t, src, tc.old, tc.repl), pipeline), tc.want)
		})
	}
}
