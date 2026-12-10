package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tool-jx3/limbus-translate/internal/batch"
	"github.com/tool-jx3/limbus-translate/internal/existing"
	"github.com/tool-jx3/limbus-translate/internal/fields"
	"github.com/tool-jx3/limbus-translate/internal/gitx"
	"github.com/tool-jx3/limbus-translate/internal/pack"
	"github.com/tool-jx3/limbus-translate/internal/raw"
	"github.com/tool-jx3/limbus-translate/internal/rules"
	"github.com/tool-jx3/limbus-translate/internal/store"
	"github.com/tool-jx3/limbus-translate/internal/units"
)

// The rules of the plan tests: three families (story, skill and the catch-all
// other), one approved term with a forbidden rendering, and id, model and key
// as identifier fields.
const (
	testRouting = `families:
  - id: story
    nodes: ["StoryData/"]
    guide: guides/families.md
  - id: skill
    nodes: ["Skills*"]
    guide: guides/families.md
  - id: other
    nodes: []
    guide: guides/families.md
priority: [story, skill, other]
`
	testGlossary = `- kr: 마법
  zh: 魔法
  forbidden: [法術]
  status: approved
`
	testFieldRules = "identifier_fields: [id, model, key]\n"

	testRulesCommit = "rules1"
	tag1            = "raw-20261029"
	tag2            = "raw-20261105"
)

// snapshotDates are the created_at of the snapshots planEnv.snapshot takes, in
// order: the tags are raw-20261029, raw-20261105, raw-20261112.
var snapshotDates = []string{"2026-10-29 02:55:23", "2026-11-05 02:55:23", "2026-11-12 02:55:23"}

// planEnv is a repo the plan works in: the rules at root, a raw worktree that
// takes snapshots, and the tw store.
type planEnv struct {
	t      *testing.T
	root   string
	rawWT  string
	twRoot string
	tags   []string
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newPlanEnv(t *testing.T) *planEnv {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, rules.RoutingFile, testRouting)
	writeFile(t, root, rules.GlossaryFile, testGlossary)
	writeFile(t, root, "rules/fields.manual.yaml", testFieldRules)
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rules.CharactersDir)), 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, root, "init", "-q", "-b", "main")
	gitIn(t, root, "config", "user.name", "Test")
	gitIn(t, root, "config", "user.email", "test@example.com")
	gitIn(t, root, "config", "commit.gpgsign", "false")
	gitIn(t, root, "config", "tag.gpgsign", "false")
	gitIn(t, root, "add", "-A")
	gitIn(t, root, "commit", "-q", "-m", "rules")
	e := &planEnv{t: t, root: root, rawWT: filepath.Join(root, ".work", "raw"), twRoot: filepath.Join(root, ".work", "tw")}
	if err := gitx.EnsureWorktree(root, "raw", e.rawWT); err != nil {
		t.Fatal(err)
	}
	return e
}

// snapshot commits kr (file name to JSON text, such as "StoryData/S1.json")
// as the next snapshot, with EN and JP packs that share no file with it, and
// returns its tag.
func (e *planEnv) snapshot(kr map[string]string) string {
	e.t.Helper()
	return e.snapshotLangs(kr, nil, nil)
}

// snapshotLangs is snapshot with EN and JP files as well.
func (e *planEnv) snapshotLangs(kr, en, jp map[string]string) string {
	e.t.Helper()
	dir := e.t.TempDir()
	packs := map[string]string{}
	for _, l := range []struct {
		lang, prefix string
		files        map[string]string
	}{
		{"kr", "KR_", kr},
		{"en", "EN_", map[string]string{"Empty.json": "{}"}},
		{"jp", "JP_", map[string]string{"Empty.json": "{}"}},
	} {
		files := l.files
		switch l.lang {
		case "en":
			for f, text := range en {
				files[f] = text
			}
		case "jp":
			for f, text := range jp {
				files[f] = text
			}
		}
		for file, text := range files {
			d, name := filepath.Split(filepath.FromSlash(file))
			writeFile(e.t, filepath.Join(dir, l.lang), filepath.ToSlash(filepath.Join(d, l.prefix+name)), text)
		}
		packs[l.lang] = filepath.Join(dir, l.lang)
	}
	n := len(e.tags)
	tag, _, err := raw.Snapshot(e.rawWT, packs, raw.Source{Token: fmt.Sprintf("token%d", n+1), CreatedAt: snapshotDates[n]})
	if err != nil {
		e.t.Fatal(err)
	}
	e.tags = append(e.tags, tag)
	return tag
}

func (e *planEnv) store() *store.Store { return store.Open(e.twRoot) }

func (e *planEnv) inputs(buildRawTag string) Inputs {
	e.t.Helper()
	set, err := pack.OpenRaw(e.rawWT)
	if err != nil {
		e.t.Fatal(err)
	}
	r, err := rules.Load(e.root)
	if err != nil {
		e.t.Fatal(err)
	}
	fr, err := fields.Load(e.root)
	if err != nil {
		e.t.Fatal(err)
	}
	return Inputs{
		Root: e.root, RawWorktree: e.rawWT, TWRoot: e.twRoot, RulesCommit: testRulesCommit, BuildRawTag: buildRawTag,
		Src: set, Frozen: []string{"BgmLyrics/**"}, Fields: fr, Rules: r, TmpDir: e.t.TempDir(),
	}
}

// run plans with buildRawTag as the raw tag of the last build.
func (e *planEnv) run(buildRawTag string) *Summary {
	e.t.Helper()
	sum, err := Run(e.inputs(buildRawTag))
	if err != nil {
		e.t.Fatal(err)
	}
	return sum
}

func (e *planEnv) seed(recs []store.Record, pending []store.PendingItem) {
	e.t.Helper()
	if err := e.store().SaveRecords(recordsOf(recs...)); err != nil {
		e.t.Fatal(err)
	}
	if err := e.store().SavePending(pending); err != nil {
		e.t.Fatal(err)
	}
}

func (e *planEnv) records() map[string]store.Record {
	e.t.Helper()
	recs, err := e.store().LoadRecords()
	if err != nil {
		e.t.Fatal(err)
	}
	return recs
}

func (e *planEnv) pending() map[string]store.PendingItem {
	e.t.Helper()
	items, err := e.store().LoadPending()
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]store.PendingItem{}
	for _, it := range items {
		out[it.Key] = it
	}
	return out
}

func (e *planEnv) applied() store.Applied {
	e.t.Helper()
	a, err := e.store().LoadApplied()
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

// again plans once more and fails the test if that changes the records or the
// queue: a plan of inputs it has planned already changes nothing.
func (e *planEnv) again() *Summary {
	e.t.Helper()
	recs, pending := e.records(), e.pending()
	sum := e.run("")
	if got := e.records(); !reflect.DeepEqual(got, recs) {
		e.t.Errorf("a second plan changed the records:\n got %v\nwant %v", got, recs)
	}
	if got := e.pending(); !reflect.DeepEqual(got, pending) {
		e.t.Errorf("a second plan changed the pending items:\n got %v\nwant %v", got, pending)
	}
	return sum
}

func (e *planEnv) rule(rel, content string) { writeFile(e.t, e.root, rel, content) }

type obj = map[string]any

// dataList is a file whose dataList holds entries.
func dataList(entries ...obj) string {
	data, err := json.Marshal(obj{"dataList": entries})
	if err != nil {
		panic(err)
	}
	return string(data)
}

func at(file, pointer string) string { return units.Key(file, pointer) }

func descKey(file string, i int) string { return at(file, fmt.Sprintf("/dataList/%d/desc", i)) }

// copied is the copy record of a unit whose KR text is kr.
func copied(key, kr string) store.Record {
	return store.Record{Key: key, KRSha: units.KRSha(kr), ZH: kr, Origin: store.OriginCopy, Since: tag1, Rules: "abc123"}
}

// adjustment is one entry of an adjustment file.
func adjustment(key, kr, zh string) string {
	return fmt.Sprintf("- key: %s\n  raw: %s\n  kr_sha: %s\n  zh: %s\n  reason: 更好\n  rule: one-off\n", key, tag1, units.KRSha(kr), zh)
}

func TestPlanWithoutTransitionChangesNothing(t *testing.T) {
	e := newPlanEnv(t)
	const s1 = "StoryData/S1.json"
	e.snapshot(map[string]string{
		s1:              dataList(obj{"id": 0, "model": "이상", "content": "오늘은 날씨가 좋다."}, obj{"id": 1, "model": "파우스트", "content": "그렇군요."}),
		"Skills_A.json": dataList(obj{"id": 1, "name": "베기", "desc": "적에게 피해를 준다"}),
	})
	recs := []store.Record{
		copied(at(s1, "/dataList/0/model"), "이상"),
		copied(at(s1, "/dataList/1/model"), "파우스트"),
		translated(at(s1, "/dataList/0/content"), "오늘은 날씨가 좋다.", "今天天氣真好。"),
		translated(at("Skills_A.json", "/dataList/0/name"), "베기", "斬擊"),
	}
	pending := []store.PendingItem{
		{Key: at(s1, "/dataList/1/content"), Reason: ReasonNew},
		{Key: descKey("Skills_A.json", 0), Reason: ReasonKRChanged, PrevKR: "피해", PrevZH: "傷害"},
	}
	e.seed(recs, pending)
	beforeRecs, beforePending := e.records(), e.pending()

	sum := e.run("")

	if got := e.records(); !reflect.DeepEqual(got, beforeRecs) {
		t.Errorf("records changed:\n got %v\nwant %v", got, beforeRecs)
	}
	if got := e.pending(); !reflect.DeepEqual(got, beforePending) {
		t.Errorf("pending changed:\n got %v\nwant %v", got, beforePending)
	}
	if sum.RawTag != tag1 || sum.PrevRawTag != tag1 || sum.RulesCommit != testRulesCommit {
		t.Errorf("tags = %q from %q under %q, want %s from itself under %s", sum.RawTag, sum.PrevRawTag, sum.RulesCommit, tag1, testRulesCommit)
	}
	if !reflect.DeepEqual(sum.Changes, Changes{}) {
		t.Errorf("Changes = %+v, want all zero", sum.Changes)
	}
	if sum.Copy != 0 || sum.Reused != 0 || len(sum.RequeueApplied) != 0 || len(sum.RewriteApplied) != 0 {
		t.Errorf("summary = %+v, want nothing copied, reused or applied", sum)
	}
	if sum.Pending != 2 {
		t.Errorf("Pending = %d, want 2", sum.Pending)
	}
}

// A second plan of the same snapshot changes nothing: every requeue and
// rewrite file is applied once, and none of them touches a unit whose source
// steps 1 to 3 decide (a copy, an adjusted unit), which the next plan would
// only set back. Reuse runs after the rule files, so it sees what they fixed.
// Nor does what a first plan does to the queue: a rewrite that reaches a
// pending item's previous translation, a request carried over to an entry
// numbered again, a frozen copy that the field rules translate now, a record
// of another KR text queued as changed, a request that resets a unit waiting
// for a person.
func TestPlanTwiceIsIdempotent(t *testing.T) {
	e := newPlanEnv(t)
	const (
		s1       = "StoryData/S1.json"
		skills   = "Skills_A.json"
		passives = "Passives.json"
		bgm      = "BgmLyrics/L.json"
		magic    = "마법으로 적을 공격합니다"
		passive  = "공격을 받으면 바로 반격합니다"
	)
	adjusted, copyKey := descKey(skills, 1), at(skills, "/dataList/2/key")
	asked, lyricCode := descKey("Skills_B.json", 0), at(bgm, "/dataList/0/code")
	stale, stuck := descKey("Skills_S.json", 0), descKey("Skills_R.json", 0)
	skillsV1 := dataList(obj{"id": 1, "desc": "피해량이 2배 증가한다"}, obj{"id": 2, "desc": "적에게 2배 피해를 준다"}, obj{"id": 3, "key": "2_SLASH"})
	unchanged := map[string]string{
		"Skills_B.json": dataList(obj{"id": 1, "desc": "아군의 피해가 2배가 된다"}),
		"Skills_S.json": dataList(obj{"id": 1, "desc": "새로 고친 설명입니다"}),
		"Skills_R.json": dataList(obj{"id": 1, "desc": "아군을 치유하고 보호막을 줍니다"}),
		bgm:             dataList(obj{"id": 1, "code": "첫 소절 코드"}),
	}
	with := func(files map[string]string) map[string]string {
		for f, text := range unchanged {
			files[f] = text
		}
		return files
	}
	// The field rules of the first snapshot do not translate the code field.
	e.rule("rules/fields.manual.yaml", "identifier_fields: [id, model, key, code]\n")
	e.snapshot(with(map[string]string{
		s1: dataList(
			obj{"id": 0, "model": "이상", "content": "첫 번째 줄입니다."},
			obj{"id": 1, "model": "파우스트", "content": "두 번째 줄입니다."},
			obj{"id": 2, "model": "이상", "content": "세 번째 줄입니다."}),
		skills:          skillsV1,
		"Skills_M.json": dataList(obj{"id": 1, "desc": magic}),
		passives:        dataList(obj{"id": 1, "desc": passive}),
	}))
	stuckRec := store.Record{Key: stuck, KRSha: units.KRSha("아군을 치유하고 보호막을 줍니다"), ZH: "Heals allies", Origin: store.OriginFallback, Since: tag1, Flags: []string{store.FlagNeedsReview}}
	e.seed([]store.Record{
		translated(asked, "아군의 피해가 2배가 된다", "我方傷害變為2倍"),
		translated(descKey(passives, 0), passive, "受到攻擊時立刻反擊"),
		translated(stale, "예전 설명입니다", "舊的說明"), // made from another KR text
		stuckRec,
		copied(at(s1, "/dataList/0/model"), "이상"),
		copied(at(s1, "/dataList/1/model"), "파우스트"),
		copied(at(s1, "/dataList/2/model"), "이상"),
		translated(at(s1, "/dataList/0/content"), "첫 번째 줄입니다.", "這是第一行。"),
		translated(at(s1, "/dataList/1/content"), "두 번째 줄입니다.", "這是第二行。"),
		translated(at(s1, "/dataList/2/content"), "세 번째 줄입니다.", "這是第三行。"),
		translated(descKey(skills, 0), "피해량이 2배 증가한다", "傷害增加2倍"),
		translated(adjusted, "적에게 2배 피해를 준다", "對敵人造成兩倍傷害"),
		copied(copyKey, "2_SLASH"),
		translated(descKey("Skills_M.json", 0), magic, "用法術攻擊敵人"), // 마법 is 魔法, never 法術
	}, []store.PendingItem{
		{Key: asked, Reason: "requeue", PrevZH: "我方傷害變為2倍", Hint: "語氣"},
		{Key: descKey(passives, 0), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您"},
		{Key: stuck, Reason: ReasonNew, Attempts: 3, Flags: []string{store.FlagNeedsReview}, LastError: "hangul: 譯文含諺文"},
	})
	e.rule("rules/adjustments/2026-11-01-wording.yaml", adjustment(adjusted, "적에게 2배 피해를 준다", "對敵人造成2倍傷害。"))
	e.run("") // the state belongs to the first snapshot
	if rec := e.records()[lyricCode]; rec.Origin != store.OriginCopy {
		t.Fatalf("the code field of the frozen file = %+v, want it copied under the first field rules", rec)
	}

	// The field rules translate the code field now.
	e.rule("rules/fields.manual.yaml", testFieldRules)
	e.snapshot(with(map[string]string{
		s1: dataList(
			obj{"id": 0, "model": "이상", "content": "첫 번째 줄입니다."},
			obj{"id": 1, "model": "그레고르", "content": "새로 들어온 줄입니다."},
			obj{"id": 2, "model": "파우스트", "content": "두 번째 줄입니다."},
			obj{"id": 3, "model": "이상", "content": "세 번째 줄을 고쳤습니다."}),
		skills:          skillsV1,
		"Skills_M.json": dataList(obj{"id": 1, "desc": magic}),
		"Skills_N.json": dataList(obj{"id": 1, "desc": magic}), // the same text, in a new file
		// Numbered again: id 1 is gone, its text is at id 2.
		passives: dataList(obj{"id": 5, "desc": "완전히 새로운 패시브입니다"}, obj{"id": 2, "desc": passive}),
	}))
	e.rule("rules/requeue/2026-11-05-honorific.yaml", "reason: 稱呼改用您\nkeys: [\"StoryData/S1.json|/dataList/2/content\"]\n")
	e.rule("rules/requeue/2026-11-05-stuck.yaml", "reason: 改用治療\nkeys: [\""+stuck+"\"]\n")
	// Every origin but copy by default, human too: the adjusted unit is in it.
	e.rule("rules/requeue/2026-11-06-skills.yaml", "reason: 全部重翻\nfiles: [\"Skills_A*\"]\n")
	e.rule("rules/rewrite/2026-11-05-space.yaml", "reason: 加空格\nfiles: [\"Skills*\"]\npattern: '(2)(倍)'\nreplace: '$1 $2'\n")
	// It names the origins of the adjusted unit and of the copy.
	e.rule("rules/rewrite/2026-11-06-held.yaml", "reason: 加空格\nfiles: [\"Skills*\"]\norigins: [human, copy]\npattern: '(2)(倍|_)'\nreplace: '$1 $2'\n")
	// It fixes the translation that Skills_N.json can then reuse.
	e.rule("rules/rewrite/2026-11-07-magic.yaml", "reason: 마법 是魔法\nfiles: [\"Skills_M*\"]\npattern: '法術'\nreplace: '魔法'\n")

	first := e.run("")
	recs1, pending1, applied1 := e.records(), e.pending(), e.applied()
	appliedJSON1, err := os.ReadFile(filepath.Join(e.twRoot, ".meta", "applied.json"))
	if err != nil {
		t.Fatal(err)
	}

	if first.PrevRawTag != tag1 || first.RawTag != tag2 {
		t.Errorf("first run: %s from %s, want %s from %s", first.RawTag, first.PrevRawTag, tag2, tag1)
	}
	if want := []Applied{{ID: "2026-11-05-honorific", Units: 1}, {ID: "2026-11-05-stuck", Units: 1}, {ID: "2026-11-06-skills", Units: 1}}; !reflect.DeepEqual(first.RequeueApplied, want) {
		t.Errorf("first RequeueApplied = %+v, want %+v", first.RequeueApplied, want)
	}
	if want := []Applied{{ID: "2026-11-05-space", Units: 2}, {ID: "2026-11-06-held", Units: 0}, {ID: "2026-11-07-magic", Units: 1}}; !reflect.DeepEqual(first.RewriteApplied, want) {
		t.Errorf("first RewriteApplied = %+v, want %+v", first.RewriteApplied, want)
	}
	for _, c := range []struct {
		what string
		key  string
		want store.PendingItem
	}{
		{"the item whose previous translation was rewritten", asked, store.PendingItem{Key: asked, Reason: "requeue", PrevZH: "我方傷害變為2 倍", Hint: "語氣"}},
		{"the request carried to the renumbered entry", descKey(passives, 1), store.PendingItem{Key: descKey(passives, 1), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您"}},
		{"the new entry at the old key", descKey(passives, 0), store.PendingItem{Key: descKey(passives, 0), Reason: ReasonNew}},
		{"the frozen unit the field rules translate now", lyricCode, store.PendingItem{Key: lyricCode, Reason: ReasonNew}},
		{"the record of another KR text", stale, store.PendingItem{Key: stale, Reason: ReasonKRChanged, PrevZH: "舊的說明"}},
		{"the unit the request reset", stuck, store.PendingItem{Key: stuck, Reason: ReasonNew, Hint: "改用治療"}},
	} {
		if got := pending1[c.key]; !reflect.DeepEqual(got, c.want) {
			t.Errorf("first run: %s = %+v\nwant %+v", c.what, got, c.want)
		}
	}
	for _, key := range []string{descKey(passives, 1), lyricCode} {
		if rec, has := recs1[key]; has {
			t.Errorf("first run: %s has the record %+v, want none", key, rec)
		}
	}
	if got := recs1[asked].ZH; got != "我方傷害變為2 倍" {
		t.Errorf("rewritten zh of the pending unit = %q, want 我方傷害變為2 倍", got)
	}
	if got := recs1[descKey(skills, 0)].ZH; got != "傷害增加2 倍" {
		t.Errorf("rewritten zh = %q, want 傷害增加2 倍", got)
	}
	if it := pending1[at(s1, "/dataList/2/content")]; it.Reason != "requeue" || it.Hint != "稱呼改用您" || it.PrevZH != "這是第二行。" {
		t.Errorf("requeued item = %+v, want reason requeue with the hint and the old translation", it)
	}
	if it := pending1[descKey(skills, 0)]; it.Reason != "requeue" || it.Hint != "全部重翻" || it.PrevZH != "傷害增加2 倍" {
		t.Errorf("requeued skill = %+v, want reason requeue with the rewritten text as the old translation", it)
	}
	if got := recs1[adjusted]; got.Origin != store.OriginHuman || got.ZH != "對敵人造成2倍傷害。" {
		t.Errorf("adjusted unit = %+v, want the adjustment's text, not rewritten", got)
	}
	if got := recs1[copyKey]; got.Origin != store.OriginCopy || got.ZH != "2_SLASH" {
		t.Errorf("copied unit = %+v, want the KR text, not rewritten", got)
	}
	for _, key := range []string{adjusted, copyKey} {
		if it, queued := pending1[key]; queued {
			t.Errorf("%s was requeued (%+v), want it left to its source", key, it)
		}
	}
	reusedKey := descKey("Skills_N.json", 0)
	if got := recs1[reusedKey]; got.ZH != "用魔法攻擊敵人" || got.Batch != "reuse:"+descKey("Skills_M.json", 0) || first.Reused != 1 {
		t.Errorf("Skills_N = %+v (reused %d), want the rewritten translation reused", got, first.Reused)
	}
	wantApplied := store.Applied{
		Requeue: []string{"2026-11-05-honorific", "2026-11-05-stuck", "2026-11-06-skills"},
		Rewrite: []string{"2026-11-05-space", "2026-11-06-held", "2026-11-07-magic"},
	}
	if !reflect.DeepEqual(applied1, wantApplied) {
		t.Errorf("applied = %+v, want %+v", applied1, wantApplied)
	}

	second := e.run("")

	if got := e.records(); !reflect.DeepEqual(got, recs1) {
		t.Errorf("second run changed the records:\n got %v\nwant %v", got, recs1)
	}
	if got := e.pending(); !reflect.DeepEqual(got, pending1) {
		t.Errorf("second run changed the pending items:\n got %v\nwant %v", got, pending1)
	}
	appliedJSON2, err := os.ReadFile(filepath.Join(e.twRoot, ".meta", "applied.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(appliedJSON2) != string(appliedJSON1) {
		t.Errorf("second run changed applied.json:\n%s\nwant\n%s", appliedJSON2, appliedJSON1)
	}
	if len(second.RequeueApplied) != 0 || len(second.RewriteApplied) != 0 || second.Reused != 0 || second.Copy != 0 {
		t.Errorf("second run: applied %+v and %+v, reused %d, copied %d; want nothing again", second.RequeueApplied, second.RewriteApplied, second.Reused, second.Copy)
	}
}

// A plan of a snapshot that was planned already keeps what that snapshot
// brought, for the report and the review issue of its raw tag; what the run
// did itself is counted afresh (R15).
func TestPlanRerunKeepsWhatTheSnapshotBrought(t *testing.T) {
	e := newPlanEnv(t)
	const bgm = "BgmLyrics/L.json"
	e.snapshot(map[string]string{
		"StoryData/S1.json": dataList(obj{"id": 0, "model": "이상", "content": "줄 하나"}),
		bgm:                 dataList(obj{"id": 1, "content": "노래 가사"}),
	})
	e.seed([]store.Record{
		copied(at("StoryData/S1.json", "/dataList/0/model"), "이상"),
		translated(at("StoryData/S1.json", "/dataList/0/content"), "줄 하나", "第一行"),
		translated(at(bgm, "/dataList/0/content"), "노래 가사", "歌詞"),
	}, nil)
	e.snapshot(map[string]string{
		"StoryData/S1.json": dataList(obj{"id": 0, "model": "이상", "content": "줄 하나"}, obj{"id": 1, "model": "새인물", "content": "줄 둘"}),
		bgm:                 dataList(obj{"id": 1, "content": "바뀐 노래 가사"}),
		"Misc.json":         dataList(obj{"id": 1, "desc": "새 파일"}),
	})
	e.rule("rules/requeue/2026-11-05-story.yaml", "reason: 重翻\nfiles: [\"StoryData/**\"]\n")

	first := e.run(tag1)
	if first.PrevRawTag != tag1 || first.Changes.New == 0 || len(first.FrozenChanged) != 1 || len(first.NewSpeakers) != 1 ||
		len(first.NewFilesDefaultFamily) != 1 || len(first.RequeueApplied) != 1 {
		t.Fatalf("first run = %+v, want a transition with a frozen change, a new speaker, a new file and a request applied", first)
	}

	second := e.run(tag1)

	if second.RawTag != tag2 || second.PrevRawTag != first.PrevRawTag || !reflect.DeepEqual(second.Changes, first.Changes) ||
		!reflect.DeepEqual(second.FrozenChanged, first.FrozenChanged) || !reflect.DeepEqual(second.NewSpeakers, first.NewSpeakers) ||
		!reflect.DeepEqual(second.NewFilesDefaultFamily, first.NewFilesDefaultFamily) {
		t.Errorf("second run = %+v\nwant what the snapshot brought kept from %+v", second, first)
	}
	if len(second.RequeueApplied) != 0 || len(second.RewriteApplied) != 0 || second.Copy != 0 {
		t.Errorf("second run applied %+v and %+v and copied %d, want nothing", second.RequeueApplied, second.RewriteApplied, second.Copy)
	}
	if second.Pending != first.Pending {
		t.Errorf("second run Pending = %d, want %d: nothing changed", second.Pending, first.Pending)
	}
}

// A request for a unit that is queued already, and that same-text reuse can
// fill, still reaches the translator: the unit takes the translation and is
// sent back with it as the previous one and the request's hint. A record a
// request sends back serves no reuse. Neither changes on the next plan.
func TestPlanRequestFilesAndReuse(t *testing.T) {
	e := newPlanEnv(t)
	const (
		oldKR, newKR = "적을 공격합니다 아주 길게 옛날", "적을 공격합니다 아주 길게 새것"
		guard        = "방어 자세를 취하고 반격합니다"
	)
	a, b, d, newE := descKey("Skills_A.json", 0), descKey("Skills_B.json", 0), descKey("Skills_D.json", 0), descKey("Skills_E.json", 0)
	e.snapshot(map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": newKR}),
		"Skills_B.json": dataList(obj{"id": 1, "desc": oldKR}),
		"Skills_D.json": dataList(obj{"id": 1, "desc": guard}),
	})
	e.seed([]store.Record{
		translated(a, newKR, "攻擊敵人，非常長，新"),
		translated(b, oldKR, "攻擊敵人，非常長，舊"),
		translated(d, guard, "擺出防禦姿勢並反擊"),
	}, nil)
	e.snapshot(map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": newKR}),
		"Skills_B.json": dataList(obj{"id": 1, "desc": newKR}), // now A's text: kr-changed, and A has it
		"Skills_D.json": dataList(obj{"id": 1, "desc": guard}),
		"Skills_E.json": dataList(obj{"id": 1, "desc": guard}), // D's text, in a new file
	})
	e.rule("rules/requeue/2026-11-05-b.yaml", "reason: 用您\nkeys: [\""+b+"\"]\n")
	e.rule("rules/requeue/2026-11-05-d.yaml", "reason: 重翻\nfiles: [\"Skills_D*\"]\n")

	first := e.run(tag1)
	recs1, pending1 := e.records(), e.pending()

	if it, queued := pending1[b]; !queued || it.Reason != "requeue" || it.Hint != "用您" || it.PrevZH != "攻擊敵人，非常長，新" {
		t.Errorf("B pending = %+v (queued %v), want it requeued with the hint and the reused text as the old translation", it, queued)
	}
	if got := recs1[b]; got.ZH != "攻擊敵人，非常長，新" || got.Batch != "reuse:"+a {
		t.Errorf("B record = %+v, want A's translation until B is translated again", got)
	}
	if it := pending1[newE]; it.Reason != ReasonNew {
		t.Errorf("E pending = %+v, want it new: the translation of D is sent back", it)
	}
	if got, has := recs1[newE]; has {
		t.Errorf("E has the record %+v, want none", got)
	}
	if want := []Applied{{ID: "2026-11-05-b", Units: 1}, {ID: "2026-11-05-d", Units: 1}}; !reflect.DeepEqual(first.RequeueApplied, want) || first.Reused != 1 {
		t.Errorf("RequeueApplied = %+v, Reused = %d; want %+v and 1", first.RequeueApplied, first.Reused, want)
	}

	second := e.run("")

	if got := e.records(); !reflect.DeepEqual(got, recs1) {
		t.Errorf("second run changed the records:\n got %v\nwant %v", got, recs1)
	}
	if got := e.pending(); !reflect.DeepEqual(got, pending1) {
		t.Errorf("second run changed the pending items:\n got %v\nwant %v", got, pending1)
	}
	if len(second.RequeueApplied) != 0 || second.Reused != 0 {
		t.Errorf("second run applied %+v and reused %d, want nothing", second.RequeueApplied, second.Reused)
	}
}

// A request file on main that names a unit waiting for a person (needs_review)
// resets it, as lct requeue --needs-review does where the state is: people
// intervene only through main (R15). The unit is handed out again with the
// request's reason as its hint, and its record stays until then. The file is
// applied once.
func TestPlanRequestResetsAUnitWaitingForAPerson(t *testing.T) {
	e := newPlanEnv(t)
	const kr = "아군을 치유하고 보호막을 줍니다"
	key := descKey("Skills_A.json", 0)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": kr})})
	fallback := store.Record{Key: key, KRSha: units.KRSha(kr), ZH: "Heals allies", Origin: store.OriginFallback, Since: tag1, Flags: []string{store.FlagNeedsReview}}
	e.seed([]store.Record{fallback}, []store.PendingItem{{
		Key: key, Reason: ReasonNew, Attempts: 3, Flags: []string{store.FlagNeedsReview}, LastError: "hangul: 譯文含諺文",
		Lease: &store.Lease{Batch: "b-9", Until: time.Now().Add(time.Hour)},
	}})
	if sum := e.run(""); sum.Pending != 0 {
		t.Fatalf("before the request: Pending = %d, want 0 (the unit waits for a person)", sum.Pending)
	}
	e.rule("rules/requeue/2026-11-05-stuck.yaml", "reason: 改用治療\nkeys: [\""+key+"\"]\n")

	sum := e.run("")

	got := e.pending()[key]
	if want := (store.PendingItem{Key: key, Reason: ReasonNew, Hint: "改用治療"}); !reflect.DeepEqual(got, want) {
		t.Errorf("pending item = %+v\nwant %+v", got, want)
	}
	if !batch.Claimable(got, time.Now()) || sum.Pending != 1 {
		t.Errorf("Claimable = %v, Pending = %d; want the unit handed out again", batch.Claimable(got, time.Now()), sum.Pending)
	}
	if want := []Applied{{ID: "2026-11-05-stuck", Units: 1}}; !reflect.DeepEqual(sum.RequeueApplied, want) {
		t.Errorf("RequeueApplied = %+v, want %+v", sum.RequeueApplied, want)
	}
	if rec := e.records()[key]; !reflect.DeepEqual(rec, fallback) {
		t.Errorf("record = %+v, want the stand-in kept until the unit is translated: %+v", rec, fallback)
	}
	if again := e.again(); len(again.RequeueApplied) != 0 || again.Pending != 1 {
		t.Errorf("second plan: RequeueApplied = %+v, Pending = %d; want nothing applied and the unit still claimable", again.RequeueApplied, again.Pending)
	}
}

func TestPlanCopiesUnitsTheFieldRulesSkip(t *testing.T) {
	e := newPlanEnv(t)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "name": "베기"})})
	e.seed([]store.Record{translated(at("Skills_A.json", "/dataList/0/name"), "베기", "斬擊")}, nil)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "name": "베기", "key": "SLASH_1"})})

	sum := e.run(tag1)

	key := at("Skills_A.json", "/dataList/0/key")
	rec, ok := e.records()[key]
	want := store.Record{Key: key, KRSha: units.KRSha("SLASH_1"), ZH: "SLASH_1", Origin: store.OriginCopy, Since: tag2, Rules: testRulesCommit}
	if !ok || !reflect.DeepEqual(rec, want) {
		t.Errorf("record of the new key field = %+v, want %+v", rec, want)
	}
	if _, queued := e.pending()[key]; queued {
		t.Errorf("%s is pending, want it copied", key)
	}
	if sum.Copy != 1 || sum.Changes.New != 1 {
		t.Errorf("Copy = %d, New = %d, want 1 and 1", sum.Copy, sum.Changes.New)
	}
}

func TestPlanAdjustmentBeatsTheRecord(t *testing.T) {
	e := newPlanEnv(t)
	const kr = "적에게 피해를 준다"
	key := descKey("Skills_A.json", 0)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": kr})})
	e.seed([]store.Record{translated(key, kr, "對敵人造成傷害")},
		[]store.PendingItem{{Key: key, Reason: "requeue", PrevZH: "對敵人造成傷害", Hint: "加句號"}})
	e.rule("rules/adjustments/2026-11-01-wording.yaml", adjustment(key, kr, "對敵人造成傷害。"))

	sum := e.run("")

	want := store.Record{Key: key, KRSha: units.KRSha(kr), ZH: "對敵人造成傷害。", Origin: store.OriginHuman, Since: tag1, Rules: testRulesCommit, Batch: "adjustment:2026-11-01-wording.yaml"}
	if got := e.records()[key]; !reflect.DeepEqual(got, want) {
		t.Errorf("record = %+v, want %+v", got, want)
	}
	if _, queued := e.pending()[key]; queued {
		t.Errorf("%s is still pending, want the adjustment to settle it", key)
	}
	if sum.Adjustments.Applied != 1 || len(sum.Adjustments.Moved) != 0 || len(sum.Adjustments.Expired) != 0 {
		t.Errorf("Adjustments = %+v, want one applied", sum.Adjustments)
	}
}

func TestPlanQueuesAnExpiredAdjustmentOnce(t *testing.T) {
	e := newPlanEnv(t)
	const oldKR, newKR = "적에게 피해를 준다", "적에게 큰 피해를 준다"
	key := descKey("Skills_A.json", 0)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": oldKR})})
	e.seed([]store.Record{translated(key, oldKR, "對敵人造成傷害")}, nil)
	e.rule("rules/adjustments/2026-11-01-wording.yaml", adjustment(key, oldKR, "對敵人造成傷害。"))
	if sum := e.run(""); sum.Adjustments.Applied != 1 {
		t.Fatalf("first run: Adjustments = %+v, want one applied", sum.Adjustments)
	}

	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": newKR})})
	sum := e.run("")

	it, queued := e.pending()[key]
	if !queued || it.Reason != "adjustment-expired" || it.Refs["adjustment"] != "對敵人造成傷害。" {
		t.Errorf("pending item = %+v (queued %v), want adjustment-expired with the adjustment as a reference", it, queued)
	}
	if want := []string{key}; !reflect.DeepEqual(sum.Adjustments.Expired, want) {
		t.Errorf("Expired = %q, want %q", sum.Adjustments.Expired, want)
	}

	// The unit is translated again (as batch submit does it).
	recs := e.records()
	recs[key] = store.Record{Key: key, KRSha: units.KRSha(newKR), ZH: "對敵人造成重大傷害。", Origin: store.OriginClaude, Since: tag2, Model: "m1", Batch: "b-2"}
	if err := e.store().SaveRecords(recs); err != nil {
		t.Fatal(err)
	}
	if err := e.store().SavePending(nil); err != nil {
		t.Fatal(err)
	}
	sum = e.run("")

	if it, queued := e.pending()[key]; queued {
		t.Errorf("after the translation the unit is queued again: %+v", it)
	}
	if want := []string{key}; !reflect.DeepEqual(sum.Adjustments.Expired, want) {
		t.Errorf("Expired after the translation = %q, want %q", sum.Adjustments.Expired, want)
	}
	if got := e.records()[key]; got.Origin != store.OriginClaude {
		t.Errorf("record = %+v, want the new translation kept", got)
	}
}

// The key of an adjustment names a unit of the snapshot it was made for. A
// line inserted before it moves that unit: when the unit's KR changes as well,
// the adjustment expires, and its unit, at its new key, is the one queued with
// it as a reference, not the unit its key names now (here the inserted line).
// A second plan of the snapshot leaves it so.
func TestPlanQueuesAnExpiredAdjustmentAtTheUnitsNewKey(t *testing.T) {
	e := newPlanEnv(t)
	const (
		story    = "StoryData/S1.json"
		first    = "첫 번째 줄은 그대로입니다"
		oldKR    = "두 번째 줄은 곧 바뀔 예정입니다"
		newKR    = "두 번째 줄은 이미 바뀌었습니다"
		inserted = "새로 끼워 넣은 줄입니다"
	)
	content := func(i int) string { return at(story, fmt.Sprintf("/dataList/%d/content", i)) }
	e.snapshot(map[string]string{story: dataList(obj{"id": 1, "content": first}, obj{"id": 2, "content": oldKR})})
	e.seed([]store.Record{translated(content(0), first, "第一行不變"), translated(content(1), oldKR, "第二行即將改變")}, nil)
	// Made for the first snapshot and committed, but not planned before the
	// next snapshot.
	e.rule("rules/adjustments/2026-11-01-wording.yaml", adjustment(content(1), oldKR, "第二行就要改了。"))
	e.snapshot(map[string]string{story: dataList(obj{"id": 1, "content": first}, obj{"id": 2, "content": inserted}, obj{"id": 3, "content": newKR})})

	sum := e.run(tag1)

	want := map[string]store.PendingItem{
		content(1): {Key: content(1), Reason: ReasonNew},
		content(2): {Key: content(2), Reason: ReasonAdjustmentExpired, PrevKR: oldKR, PrevZH: "第二行即將改變", Refs: map[string]string{RefAdjustment: "第二行就要改了。"}},
	}
	if got := e.pending(); !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %v\nwant %v", got, want)
	}
	if want := []string{content(1)}; !reflect.DeepEqual(sum.Adjustments.Expired, want) {
		t.Errorf("Expired = %q, want %q (the adjustment's own key)", sum.Adjustments.Expired, want)
	}

	e.run(tag1)
	if got := e.pending(); !reflect.DeepEqual(got, want) {
		t.Errorf("after a second plan pending = %v\nwant %v", got, want)
	}
}

// The summary says which unit an expired adjustment is about when that is not
// the unit its key names (here a line inserted before it moved the unit), so
// that lct adjust tidy can look at the right unit. An adjustment whose unit
// kept its key has no entry.
func TestPlanReportsTheUnitOfAnExpiredAdjustment(t *testing.T) {
	e := newPlanEnv(t)
	const (
		story    = "StoryData/S1.json"
		first    = "첫 번째 줄은 그대로입니다"
		oldKR    = "두 번째 줄은 곧 바뀔 예정입니다"
		newKR    = "두 번째 줄은 이미 바뀌었습니다"
		inserted = "새로 끼워 넣은 줄입니다"
	)
	content := func(i int) string { return at(story, fmt.Sprintf("/dataList/%d/content", i)) }
	e.snapshot(map[string]string{story: dataList(obj{"id": 1, "content": first}, obj{"id": 2, "content": oldKR})})
	e.seed([]store.Record{translated(content(0), first, "第一行不變"), translated(content(1), oldKR, "第二行即將改變")}, nil)
	e.rule("rules/adjustments/2026-11-01-wording.yaml", adjustment(content(1), oldKR, "第二行就要改了。"))
	e.snapshot(map[string]string{story: dataList(obj{"id": 1, "content": first}, obj{"id": 2, "content": inserted}, obj{"id": 3, "content": newKR})})

	sum := e.run(tag1)

	if want := map[string]string{content(1): content(2)}; !reflect.DeepEqual(sum.Adjustments.ExpiredUnits, want) {
		t.Errorf("ExpiredUnits = %v, want %v", sum.Adjustments.ExpiredUnits, want)
	}
	data, err := json.Marshal(sum.Adjustments)
	if err != nil || !strings.Contains(string(data), `"expired_units":{`) {
		t.Errorf("JSON = %s, %v, want expired_units", data, err)
	}
	// A second plan of the snapshot cannot follow the unit through the
	// transition again; it keeps what the first plan found.
	if again := e.run(tag1); !reflect.DeepEqual(again.Adjustments, sum.Adjustments) {
		t.Errorf("second plan: Adjustments = %+v, want %+v", again.Adjustments, sum.Adjustments)
	}

	// An adjustment whose unit kept its key has no entry, and the field is
	// left out of the JSON.
	e2 := newPlanEnv(t)
	key := descKey("Skills_A.json", 0)
	e2.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": "적에게 피해를 준다"})})
	e2.seed([]store.Record{translated(key, "적에게 피해를 준다", "對敵人造成傷害")}, nil)
	e2.rule("rules/adjustments/2026-11-01-wording.yaml", adjustment(key, "적에게 피해를 준다", "對敵人造成傷害。"))
	e2.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": "적에게 큰 피해를 준다"})})
	sum = e2.run("")
	if want := []string{key}; !reflect.DeepEqual(sum.Adjustments.Expired, want) || len(sum.Adjustments.ExpiredUnits) != 0 {
		t.Errorf("Adjustments = %+v, want %q expired and no ExpiredUnits", sum.Adjustments, want)
	}
	if data, _ := json.Marshal(sum.Adjustments); strings.Contains(string(data), "expired_units") {
		t.Errorf("JSON = %s, want no expired_units", data)
	}
}

// An adjustment made for the current snapshot names its unit by its key, a
// transition or not: one whose KR text that unit does not have expired, and
// the unit is queued with it.
func TestPlanQueuesAnExpiredAdjustmentOfTheCurrentSnapshotAtItsKey(t *testing.T) {
	e := newPlanEnv(t)
	const story = "StoryData/S1.json"
	content := func(i int) string { return at(story, fmt.Sprintf("/dataList/%d/content", i)) }
	e.snapshot(map[string]string{story: dataList(obj{"id": 1, "content": "첫 번째 줄입니다"})})
	e.seed([]store.Record{translated(content(0), "첫 번째 줄입니다", "第一行")}, nil)
	e.snapshot(map[string]string{story: dataList(obj{"id": 1, "content": "새로 들어온 줄입니다"}, obj{"id": 2, "content": "첫 번째 줄이 바뀌었습니다"})})
	// Written for the new snapshot, but with the sha of a text it lacks.
	e.rule("rules/adjustments/2026-11-05-wording.yaml", strings.ReplaceAll(adjustment(content(1), "첫 번째 줄입니다", "第一行改了。"), tag1, tag2))

	e.run(tag1)

	if it := e.pending()[content(1)]; it.Reason != ReasonAdjustmentExpired || it.Refs[RefAdjustment] != "第一行改了。" {
		t.Errorf("the unit of the key = %+v, want adjustment-expired with the adjustment as a reference", it)
	}
	if it := e.pending()[content(0)]; it.Reason != ReasonNew || len(it.Refs) != 0 {
		t.Errorf("the other unit = %+v, want new without a reference", it)
	}
}

// An adjustment stays in effect over several snapshots, at whatever key its
// text moves to, while its raw stays the snapshot it was made for. When it
// expires, its unit is the one it was in effect at: followed from there to the
// current snapshot, not looked up by its key.
func TestPlanQueuesAnExpiredAdjustmentWhereItWasInEffect(t *testing.T) {
	e := newPlanEnv(t)
	const (
		story  = "StoryData/S1.json"
		first  = "첫 번째 줄은 그대로입니다"
		oldKR  = "조정된 줄은 나중에 바뀝니다"
		newKR  = "조정된 줄은 결국 바뀌었습니다"
		insert = "두 번째 판에서 들어온 줄입니다"
		again  = "세 번째 판에서 들어온 줄입니다"
	)
	content := func(i int) string { return at(story, fmt.Sprintf("/dataList/%d/content", i)) }
	e.snapshot(map[string]string{story: dataList(obj{"id": 1, "content": first}, obj{"id": 2, "content": oldKR})})
	e.seed([]store.Record{translated(content(0), first, "第一行不變"), translated(content(1), oldKR, "調整過的那行")}, nil)
	e.rule("rules/adjustments/2026-11-01-wording.yaml", adjustment(content(1), oldKR, "調整過的那一行。"))
	if sum := e.run(""); sum.Adjustments.Applied != 1 {
		t.Fatalf("first snapshot: Adjustments = %+v, want one applied", sum.Adjustments)
	}

	e.snapshot(map[string]string{story: dataList(obj{"id": 1, "content": first}, obj{"id": 2, "content": insert}, obj{"id": 3, "content": oldKR})})
	if sum := e.run(""); !reflect.DeepEqual(sum.Adjustments.Moved, []MovedKey{{From: content(1), To: content(2)}}) {
		t.Fatalf("second snapshot: Adjustments = %+v, want the adjustment moved to line 3", sum.Adjustments)
	}

	e.snapshot(map[string]string{story: dataList(obj{"id": 1, "content": first}, obj{"id": 2, "content": insert}, obj{"id": 3, "content": again}, obj{"id": 4, "content": newKR})})
	sum := e.run("")

	pending := e.pending()
	if got, want := pending[content(3)], (store.PendingItem{
		Key: content(3), Reason: ReasonAdjustmentExpired, PrevKR: oldKR, PrevZH: "調整過的那一行。",
		Refs: map[string]string{RefAdjustment: "調整過的那一行。"},
	}); !reflect.DeepEqual(got, want) {
		t.Errorf("the adjusted line = %+v\nwant %+v", got, want)
	}
	for _, key := range []string{content(1), content(2)} {
		if it := pending[key]; it.Reason != ReasonNew || len(it.Refs) != 0 {
			t.Errorf("inserted line %s = %+v, want new without a reference", key, it)
		}
	}
	if want := []string{content(1)}; !reflect.DeepEqual(sum.Adjustments.Expired, want) {
		t.Errorf("Expired = %q, want %q", sum.Adjustments.Expired, want)
	}
}

func TestPlanReusesTheSameText(t *testing.T) {
	e := newPlanEnv(t)
	const (
		long      = "같은 문장은 같은 번역을 씁니다" // 17 runes
		short     = "짧은말"               // 3 runes
		forbidden = "마법으로 적을 공격합니다"
	)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": long}, obj{"id": 2, "desc": short}, obj{"id": 3, "desc": forbidden})})
	e.seed([]store.Record{
		translated(descKey("Skills_A.json", 0), long, "相同的句子用相同的翻譯"),
		translated(descKey("Skills_A.json", 1), short, "短話"),
		translated(descKey("Skills_A.json", 2), forbidden, "用法術攻擊敵人"), // 마법 is 魔法, never 法術
	}, nil)
	e.snapshot(map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": long}, obj{"id": 2, "desc": short}, obj{"id": 3, "desc": forbidden}, obj{"id": 4, "desc": short}),
		"Skills_B.json": dataList(obj{"id": 1, "desc": long}, obj{"id": 2, "desc": short}, obj{"id": 3, "desc": forbidden}),
		"Other.json":    dataList(obj{"id": 1, "desc": long}), // another family
	})

	sum := e.run(tag1)

	recs, pending := e.records(), e.pending()
	want := store.Record{
		Key: descKey("Skills_B.json", 0), KRSha: units.KRSha(long), ZH: "相同的句子用相同的翻譯", Origin: store.OriginClaude,
		Since: tag2, Rules: testRulesCommit, Model: "m1", Batch: "reuse:" + descKey("Skills_A.json", 0),
	}
	if got := recs[want.Key]; !reflect.DeepEqual(got, want) {
		t.Errorf("record of the same text in another file = %+v, want %+v", got, want)
	}
	if got := recs[descKey("Skills_A.json", 3)]; got.ZH != "短話" || got.Batch != "reuse:"+descKey("Skills_A.json", 1) {
		t.Errorf("record of the short text in the same file = %+v, want 短話 reused", got)
	}
	for _, key := range []string{descKey("Skills_A.json", 3), descKey("Skills_B.json", 0)} {
		if it, queued := pending[key]; queued {
			t.Errorf("%s is pending (%+v), want it reused", key, it)
		}
	}
	for _, key := range []string{descKey("Skills_B.json", 1), descKey("Skills_B.json", 2), descKey("Other.json", 0)} {
		if _, has := recs[key]; has {
			t.Errorf("%s has a record %+v, want it not reused", key, recs[key])
		}
		if it := pending[key]; it.Reason != ReasonNew {
			t.Errorf("%s pending = %+v, want a new item", key, it)
		}
	}
	if sum.Reused != 2 {
		t.Errorf("Reused = %d, want 2", sum.Reused)
	}
}

// A glossary term that is for some files is enforced on a reused translation
// in the file the translation goes to, not in the file it comes from.
func TestPlanChecksReuseUnderTheTermsOfTheTargetFile(t *testing.T) {
	e := newPlanEnv(t)
	e.rule(rules.GlossaryFile, "- kr: 마법\n  zh: 魔法\n  forbidden: [法術]\n  status: approved\n  files: [\"Skills_B*\"]\n")
	const text = "마법으로 적을 공격합니다"
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": text})})
	// Skills_A is not a file of the term, so its translation may say 法術.
	e.seed([]store.Record{translated(descKey("Skills_A.json", 0), text, "用法術攻擊敵人")}, nil)
	e.snapshot(map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": text}),
		"Skills_B.json": dataList(obj{"id": 1, "desc": text}),
		"Skills_C.json": dataList(obj{"id": 1, "desc": text}),
	})

	sum := e.run(tag1)

	recs, pending := e.records(), e.pending()
	if got := recs[descKey("Skills_C.json", 0)]; got.ZH != "用法術攻擊敵人" || got.Batch != "reuse:"+descKey("Skills_A.json", 0) {
		t.Errorf("record in a file the term is not for = %+v, want the translation reused", got)
	}
	if it, ok := pending[descKey("Skills_B.json", 0)]; !ok || it.Reason != ReasonNew {
		t.Errorf("Skills_B pending = %+v, %v, want a new item: the term forbids 法術 there", it, ok)
	}
	if _, has := recs[descKey("Skills_B.json", 0)]; has || sum.Reused != 1 {
		t.Errorf("Skills_B has a record %+v, Reused = %d; want no record and 1 reuse", recs[descKey("Skills_B.json", 0)], sum.Reused)
	}
}

// A rewrite is held to the terms of the file of each unit it changes.
func TestPlanChecksRewritesUnderTheTermsOfTheFileOfTheUnit(t *testing.T) {
	e := newPlanEnv(t)
	e.rule(rules.GlossaryFile, "- kr: 마법\n  zh: 魔法\n  forbidden: [法術]\n  status: approved\n  files: [\"Skills_B*\"]\n")
	const text = "마법 피해"
	e.snapshot(map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": text}),
		"Skills_B.json": dataList(obj{"id": 1, "desc": text}),
	})
	e.seed([]store.Record{
		translated(descKey("Skills_A.json", 0), text, "魔法傷害"),
		translated(descKey("Skills_B.json", 0), text, "魔法傷害"),
	}, nil)
	e.rule("rules/rewrite/2026-11-01-wording.yaml", "reason: 改用法術\nfiles: [\"Skills*\"]\npattern: '魔法'\nreplace: '法術'\n")

	e.run("")

	recs := e.records()
	if got := recs[descKey("Skills_A.json", 0)].ZH; got != "法術傷害" {
		t.Errorf("Skills_A zh = %q, want 法術傷害: the term is not for this file", got)
	}
	if got := recs[descKey("Skills_B.json", 0)].ZH; got != "魔法傷害" {
		t.Errorf("Skills_B zh = %q, want 魔法傷害 kept: the term forbids 法術 here", got)
	}
}

func TestPlanReusesADeletedUnit(t *testing.T) {
	e := newPlanEnv(t)
	const text = "번호가 바뀐 항목의 설명입니다"
	e.snapshot(map[string]string{"Skills_C.json": dataList(obj{"id": 1, "desc": text})})
	e.seed([]store.Record{translated(descKey("Skills_C.json", 0), text, "編號改了的項目說明")}, nil)
	// The entry is numbered again: id 1 is gone and id 2 is new.
	e.snapshot(map[string]string{"Skills_C.json": dataList(obj{"id": 5, "desc": "완전히 새로운 항목입니다"}, obj{"id": 2, "desc": text})})

	sum := e.run(tag1)

	recs := e.records()
	got := recs[descKey("Skills_C.json", 1)]
	if got.ZH != "編號改了的項目說明" || got.Origin != store.OriginClaude || got.Batch != "reuse:"+descKey("Skills_C.json", 0) || got.KRSha != units.KRSha(text) {
		t.Errorf("record of the renumbered entry = %+v, want the deleted unit's translation", got)
	}
	if it := e.pending()[descKey("Skills_C.json", 0)]; it.Reason != ReasonNew {
		t.Errorf("the new entry = %+v, want it pending", it)
	}
	if sum.Changes.Deleted != 1 || sum.Changes.New != 2 || sum.Reused != 1 {
		t.Errorf("Changes = %+v, Reused = %d; want 1 deleted, 2 new, 1 reused", sum.Changes, sum.Reused)
	}
}

// An entry numbered again (its id changed) is a deleted unit and a new one of
// the same text (spec 8.1). A request pending on the old unit moves to the new
// one, with its reason, hint and previous translation, and no lease: the new
// unit takes no translation in its place, not the old one and not that of
// another unit of the text, so the request is not lost. A unit of the entry
// that had no request takes its translation as before. A second plan changes
// nothing.
func TestPlanCarriesARequestAcrossRenumbering(t *testing.T) {
	e := newPlanEnv(t)
	const (
		passives = "Passives.json"
		name     = "반격 태세"
		desc     = "공격을 받으면 바로 반격합니다"
	)
	nameKey := func(i int) string { return at(passives, fmt.Sprintf("/dataList/%d/name", i)) }
	e.snapshot(map[string]string{passives: dataList(obj{"id": 1, "name": name, "desc": desc}, obj{"id": 3, "desc": desc})})
	other := translated(descKey(passives, 1), desc, "受到攻擊就立刻反擊")
	e.seed([]store.Record{
		translated(nameKey(0), name, "反擊態勢"),
		translated(descKey(passives, 0), desc, "受到攻擊時立刻反擊"),
		other,
	}, []store.PendingItem{{
		Key: descKey(passives, 0), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您",
		Lease: &store.Lease{Batch: "b-3", Until: time.Now().Add(time.Hour)},
	}})
	// id 1 is gone and its entry is id 2 now; id 3 moves up and keeps its text.
	e.snapshot(map[string]string{passives: dataList(obj{"id": 3, "desc": desc}, obj{"id": 2, "name": name, "desc": desc})})

	sum := e.run(tag1)

	recs, pending := e.records(), e.pending()
	want := map[string]store.PendingItem{
		descKey(passives, 1): {Key: descKey(passives, 1), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您"},
	}
	if !reflect.DeepEqual(pending, want) {
		t.Errorf("pending = %v\nwant %v", pending, want)
	}
	if rec, has := recs[descKey(passives, 1)]; has {
		t.Errorf("the requested unit has the record %+v, want none: it is to be translated again", rec)
	}
	if got := recs[descKey(passives, 0)]; got.ZH != other.ZH || got.Batch != other.Batch {
		t.Errorf("the entry that moved up = %+v, want its own record", got)
	}
	if got := recs[nameKey(1)]; got.ZH != "反擊態勢" || got.Batch != "reuse:"+nameKey(0) {
		t.Errorf("the name of the renumbered entry = %+v, want the deleted unit's translation", got)
	}
	if sum.Reused != 1 {
		t.Errorf("Reused = %d, want 1 (the name)", sum.Reused)
	}

	e.again()
}

// A hint on a deleted unit that was queued as new or changed (a request found
// it queued) is handed on too, with the previous texts, though the unit had no
// record. The unit that takes it over carries the hint, so same-text reuse
// does not fill it, though another unit of its text has a translation (R18).
func TestPlanHandsOnTheHintOfAQueuedUnit(t *testing.T) {
	e := newPlanEnv(t)
	const (
		passives = "Passives.json"
		changed  = "공격을 받으면 바로 반격합니다"
		shared   = "아군 전체의 공격력이 오릅니다"
	)
	e.snapshot(map[string]string{passives: dataList(obj{"id": 1, "desc": changed}, obj{"id": 2, "desc": shared}, obj{"id": 3, "desc": shared})})
	e.seed([]store.Record{translated(descKey(passives, 2), shared, "提升全體友軍的攻擊力")}, []store.PendingItem{
		{Key: descKey(passives, 0), Reason: ReasonKRChanged, PrevKR: "공격을 받으면 반격합니다", PrevZH: "受到攻擊時反擊", Hint: "用您"},
		{Key: descKey(passives, 1), Reason: ReasonNew, Hint: "語氣"},
	})
	// ids 1 and 2 are gone, their entries are ids 4 and 5 now.
	e.snapshot(map[string]string{passives: dataList(obj{"id": 4, "desc": changed}, obj{"id": 5, "desc": shared}, obj{"id": 3, "desc": shared})})

	sum := e.run(tag1)

	want := map[string]store.PendingItem{
		descKey(passives, 0): {Key: descKey(passives, 0), Reason: ReasonKRChanged, PrevKR: "공격을 받으면 반격합니다", PrevZH: "受到攻擊時反擊", Hint: "用您"},
		descKey(passives, 1): {Key: descKey(passives, 1), Reason: ReasonNew, Hint: "語氣"},
	}
	if got := e.pending(); !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %v\nwant %v", got, want)
	}
	if rec, has := e.records()[descKey(passives, 1)]; has || sum.Reused != 0 {
		t.Errorf("the new entry of the shared text has the record %+v (reused %d), want none: its hint is for a translator", rec, sum.Reused)
	}

	e.again()
}

// Same-text reuse never fills a unit that carries what a person wrote for it
// (R18, batch.CarriesInput): a hint, here of a request that found the unit
// queued as new. It stays queued with its hint, so the request reaches a
// translator, while a unit of the same text without one takes the
// translation. A second plan changes nothing.
func TestPlanReuseLeavesAUnitWithAHintQueued(t *testing.T) {
	e := newPlanEnv(t)
	const text = "같은 문장은 같은 번역을 씁니다"
	a, b, c := descKey("Skills_A.json", 0), descKey("Skills_A.json", 1), descKey("Skills_A.json", 2)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": text}, obj{"id": 2, "desc": text}, obj{"id": 3, "desc": text})})
	asked := store.PendingItem{Key: b, Reason: ReasonNew, Hint: "用您"}
	e.seed([]store.Record{translated(a, text, "相同的句子用相同的翻譯")}, []store.PendingItem{asked, {Key: c, Reason: ReasonNew}})

	sum := e.run("")

	if got := e.pending(); !reflect.DeepEqual(got, map[string]store.PendingItem{b: asked}) {
		t.Errorf("pending = %v, want only %+v", got, asked)
	}
	recs := e.records()
	if rec, has := recs[b]; has {
		t.Errorf("the unit with a hint has the record %+v, want none", rec)
	}
	if got := recs[c]; got.Batch != "reuse:"+a || sum.Reused != 1 {
		t.Errorf("the unit without a hint = %+v (reused %d), want the translation of %s", got, sum.Reused, a)
	}

	e.again()
}

// An entry is numbered again within its file, so a request on a deleted unit
// goes only to a unit of its text in the same file (R16). A unit of the text
// in another file does not take it, even when its key comes first; it is
// queued as it would be anyway (the translation sent back serves no reuse).
func TestPlanHandsARequestOnOnlyWithinItsFile(t *testing.T) {
	e := newPlanEnv(t)
	const (
		passives, abilities = "Passives.json", "Abilities.json"
		desc                = "공격을 받으면 바로 반격합니다"
	)
	e.snapshot(map[string]string{passives: dataList(obj{"id": 1, "desc": desc})})
	e.seed([]store.Record{translated(descKey(passives, 0), desc, "受到攻擊時立刻反擊")},
		[]store.PendingItem{{Key: descKey(passives, 0), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您"}})
	e.snapshot(map[string]string{
		passives:  dataList(obj{"id": 2, "desc": desc}), // id 1 numbered again
		abilities: dataList(obj{"id": 1, "desc": desc}), // the same text, in a new file
	})

	e.run(tag1)

	want := map[string]store.PendingItem{
		descKey(passives, 0):  {Key: descKey(passives, 0), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您"},
		descKey(abilities, 0): {Key: descKey(abilities, 0), Reason: ReasonNew},
	}
	if got := e.pending(); !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %v\nwant %v", got, want)
	}
	if recs := e.records(); len(recs) != 0 {
		t.Errorf("records = %v, want none", recs)
	}

	e.again()
}

// A unit that takes over the request of a deleted unit while it has a
// request of its own keeps its own item, its previous texts with it, and
// carries both hints (R17): neither request is lost. Same-text reuse leaves
// it queued, though another unit of the text has a translation (R18).
func TestPlanMergesAHandedOnRequestWithTheUnitsOwn(t *testing.T) {
	e := newPlanEnv(t)
	const (
		passives = "Passives.json"
		desc     = "공격을 받으면 바로 반격합니다"
		other    = "아군 전체의 공격력이 오릅니다"
	)
	e.snapshot(map[string]string{passives: dataList(obj{"id": 1, "desc": desc}, obj{"id": 3, "desc": other}, obj{"id": 5, "desc": desc})})
	source := translated(descKey(passives, 2), desc, "受到攻擊就立刻反擊")
	e.seed([]store.Record{
		translated(descKey(passives, 0), desc, "受到攻擊時立刻反擊"),
		translated(descKey(passives, 1), other, "提升全體友軍的攻擊力"),
		source,
	}, []store.PendingItem{
		{Key: descKey(passives, 0), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您"},
		{Key: descKey(passives, 1), Reason: "requeue", PrevZH: "提升全體友軍的攻擊力", Hint: "語氣B"},
	})
	// id 1 is gone, id 3 has the text id 1 had, and id 5 keeps it.
	e.snapshot(map[string]string{passives: dataList(obj{"id": 3, "desc": desc}, obj{"id": 5, "desc": desc})})

	sum := e.run(tag1)

	want := map[string]store.PendingItem{
		descKey(passives, 0): {Key: descKey(passives, 0), Reason: ReasonKRChanged, PrevKR: other, PrevZH: "提升全體友軍的攻擊力", Hint: "語氣B；用您"},
	}
	if got := e.pending(); !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %v\nwant %v", got, want)
	}
	if rec, has := e.records()[descKey(passives, 0)]; has || sum.Reused != 0 {
		t.Errorf("the merged unit has the record %+v (reused %d), want none: its requests are for a translator", rec, sum.Reused)
	}
	if got := e.records()[descKey(passives, 1)]; got.ZH != source.ZH {
		t.Errorf("id 5 = %+v, want its own record", got)
	}

	e.again()
}

// A request on a deleted unit shows the unit's translation as the previous
// one. A rewrite file applied in the same plan changes the records, and the
// translations requested show the rewritten text as their previous one; the
// request handed on to the entry numbered again does too, though the deleted
// unit has no record left to rewrite.
func TestPlanRewritesThePreviousTextOfAHandedOnRequest(t *testing.T) {
	e := newPlanEnv(t)
	const (
		passives = "Passives.json"
		desc     = "공격을 받으면 바로 반격합니다"
	)
	e.snapshot(map[string]string{passives: dataList(obj{"id": 1, "desc": desc})})
	e.seed([]store.Record{translated(descKey(passives, 0), desc, "受到攻擊時立刻反擊")},
		[]store.PendingItem{{Key: descKey(passives, 0), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您"}})
	e.snapshot(map[string]string{passives: dataList(obj{"id": 2, "desc": desc})}) // id 1 numbered again
	// Two files, applied in order: the second rewrites what the first wrote.
	e.rule("rules/rewrite/2026-11-05-at-once.yaml", "reason: 統一用「就」\nfiles: [\"Passives*\"]\npattern: '時立刻'\nreplace: '就立刻'\n")
	e.rule("rules/rewrite/2026-11-06-strike-back.yaml", "reason: 反擊改回擊\nfiles: [\"Passives*\"]\npattern: '反擊'\nreplace: '回擊'\n")

	sum := e.run(tag1)

	want := map[string]store.PendingItem{
		descKey(passives, 0): {Key: descKey(passives, 0), Reason: "requeue", PrevZH: "受到攻擊就立刻回擊", Hint: "用您"},
	}
	if got := e.pending(); !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %v\nwant %v", got, want)
	}
	if want := []Applied{{ID: "2026-11-05-at-once", Units: 0}, {ID: "2026-11-06-strike-back", Units: 0}}; !reflect.DeepEqual(sum.RewriteApplied, want) {
		t.Errorf("RewriteApplied = %+v, want %+v: the deleted unit's record is gone and counts in no file", sum.RewriteApplied, want)
	}

	e.again()
}

// The same two rewrite files on a unit that was not numbered again give the
// same previous translation: a deleted unit follows the rewrites as a unit
// that stays does.
func TestPlanRewritesThePreviousTextOfARequestedUnitTwice(t *testing.T) {
	e := newPlanEnv(t)
	const (
		passives = "Passives.json"
		desc     = "공격을 받으면 바로 반격합니다"
	)
	e.snapshot(map[string]string{passives: dataList(obj{"id": 1, "desc": desc})})
	e.seed([]store.Record{translated(descKey(passives, 0), desc, "受到攻擊時立刻反擊")},
		[]store.PendingItem{{Key: descKey(passives, 0), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您"}})
	e.rule("rules/rewrite/2026-11-05-at-once.yaml", "reason: 統一用「就」\nfiles: [\"Passives*\"]\npattern: '時立刻'\nreplace: '就立刻'\n")
	e.rule("rules/rewrite/2026-11-06-strike-back.yaml", "reason: 反擊改回擊\nfiles: [\"Passives*\"]\npattern: '反擊'\nreplace: '回擊'\n")

	e.run("")

	if got := e.pending()[descKey(passives, 0)].PrevZH; got != "受到攻擊就立刻回擊" {
		t.Errorf("PrevZH = %q, want 受到攻擊就立刻回擊", got)
	}
}

// The record of a deleted unit that a unit of its text takes (step 5) is the
// translation as the rewrite files of the plan leave it: they come first, and
// the reused text must not bring back the wording they replaced.
func TestPlanReusesTheRewrittenTextOfADeletedUnit(t *testing.T) {
	e := newPlanEnv(t)
	const text = "번호가 바뀐 항목의 설명입니다"
	e.snapshot(map[string]string{"Skills_C.json": dataList(obj{"id": 1, "desc": text})})
	e.seed([]store.Record{translated(descKey("Skills_C.json", 0), text, "編號改了的項目說明")}, nil)
	e.snapshot(map[string]string{"Skills_C.json": dataList(obj{"id": 5, "desc": "완전히 새로운 항목입니다"}, obj{"id": 2, "desc": text})})
	e.rule("rules/rewrite/2026-11-05-wording.yaml", "reason: 改用「條目」\nfiles: [\"Skills*\"]\npattern: '項目'\nreplace: '條目'\n")

	sum := e.run(tag1)

	got := e.records()[descKey("Skills_C.json", 1)]
	if got.ZH != "編號改了的條目說明" || got.Batch != "reuse:"+descKey("Skills_C.json", 0) || sum.Reused != 1 {
		t.Errorf("record of the renumbered entry = %+v (reused %d), want the deleted unit's translation as rewritten", got, sum.Reused)
	}
	if want := []Applied{{ID: "2026-11-05-wording", Units: 0}}; !reflect.DeepEqual(sum.RewriteApplied, want) {
		t.Errorf("RewriteApplied = %+v, want %+v", sum.RewriteApplied, want)
	}

	e.again()
}

// Two deleted units of one text in one file had requests, and the file has
// one unit of the text now: it takes the first request over, and the hint of
// the other is added to its own (joinHints), so that no request is lost.
func TestPlanMergesTheRequestsNoUnitTookOver(t *testing.T) {
	e := newPlanEnv(t)
	const (
		passives = "Passives.json"
		desc     = "공격을 받으면 바로 반격합니다"
	)
	e.snapshot(map[string]string{passives: dataList(obj{"id": 1, "desc": desc}, obj{"id": 2, "desc": desc}, obj{"id": 3, "desc": desc})})
	e.seed([]store.Record{
		translated(descKey(passives, 0), desc, "受到攻擊時立刻反擊"),
		translated(descKey(passives, 1), desc, "受到攻擊時立刻反擊"),
		translated(descKey(passives, 2), desc, "受到攻擊時立刻反擊"),
	}, []store.PendingItem{
		{Key: descKey(passives, 0), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您"},
		{Key: descKey(passives, 1), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "語氣B"},
		{Key: descKey(passives, 2), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "語氣C"},
	})
	// The three entries are one now, numbered 4.
	e.snapshot(map[string]string{passives: dataList(obj{"id": 4, "desc": desc})})

	e.run(tag1)

	want := map[string]store.PendingItem{
		descKey(passives, 0): {Key: descKey(passives, 0), Reason: "requeue", PrevZH: "受到攻擊時立刻反擊", Hint: "用您；語氣B；語氣C"},
	}
	if got := e.pending(); !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %v\nwant %v", got, want)
	}

	e.again()
}

// The unit of an adjustment that expired is translated again when it has a
// record of its KR text now that no person made; plan and lct adjust tidy
// both ask this.
func TestTranslatedAgain(t *testing.T) {
	const sha = "aaaa"
	for _, c := range []struct {
		rec  store.Record
		want bool
	}{
		{store.Record{KRSha: sha, Origin: store.OriginClaude}, true},
		{store.Record{KRSha: sha, Origin: store.OriginParatranz}, true},
		{store.Record{KRSha: sha, Origin: store.OriginCopy}, true},
		{store.Record{KRSha: sha, Origin: store.OriginHuman}, false}, // the adjustment's own
		{store.Record{KRSha: "bbbb", Origin: store.OriginClaude}, false},
	} {
		if got := TranslatedAgain(c.rec, sha); got != c.want {
			t.Errorf("TranslatedAgain(%+v) = %v, want %v", c.rec, got, c.want)
		}
	}
}

func TestJoinHints(t *testing.T) {
	for _, c := range []struct{ own, handed, want string }{
		{"語氣B", "用您", "語氣B；用您"},
		{"用您", "用您", "用您"},
		{"", "用您", "用您"},
		{"語氣B", "", "語氣B"},
		{"", "", ""},
	} {
		if got := joinHints(c.own, c.handed); got != c.want {
			t.Errorf("joinHints(%q, %q) = %q, want %q", c.own, c.handed, got, c.want)
		}
	}
}

func TestPlanReportsNewSpeakersAndFiles(t *testing.T) {
	e := newPlanEnv(t)
	const dialogue = "RPGSystem/rpg-loc-dialogue-floor-1.json"
	e.snapshot(map[string]string{
		"StoryData/S1.json": dataList(obj{"id": 0, "model": "이상", "content": "줄 하나"}, obj{"id": 1, "model": "파우스트", "content": "줄 둘"}),
		dialogue:            dataList(obj{"id": 1, "texts": []obj{{"speaker": "안내원", "content": "어서 오세요"}}}),
	})
	e.snapshot(map[string]string{
		"StoryData/S1.json": dataList(obj{"id": 0, "model": "이상", "content": "줄 하나"}, obj{"id": 1, "model": "파우스트", "content": "줄 둘"}, obj{"id": 2, "model": "새인물", "content": "줄 셋"}),
		dialogue:            dataList(obj{"id": 1, "texts": []obj{{"speaker": "안내원", "content": "어서 오세요"}, {"speaker": "새NPC", "content": "반갑습니다"}}}),
		"Misc.json":         dataList(obj{"id": 1, "desc": "새 파일"}),
		"Skills_New.json":   dataList(obj{"id": 1, "desc": "새 스킬"}),
	})

	sum := e.run(tag1)

	if want := []string{"새NPC", "새인물"}; !reflect.DeepEqual(sum.NewSpeakers, want) {
		t.Errorf("NewSpeakers = %q, want %q", sum.NewSpeakers, want)
	}
	if want := []string{"Misc.json"}; !reflect.DeepEqual(sum.NewFilesDefaultFamily, want) {
		t.Errorf("NewFilesDefaultFamily = %q, want %q", sum.NewFilesDefaultFamily, want)
	}
}

// The plan keeps the new speakers and files a snapshot brought; Unanswered
// leaves out those the rules answer now: a model a character guide knows, a
// file the routing puts in a family of its own. The summary itself is not
// changed.
func TestSummaryUnanswered(t *testing.T) {
	e := newPlanEnv(t)
	e.rule(rules.CharactersDir+"/mona.md", "---\nid: mona\nname: 莫娜\nmodels: [새인물]\nmodels_other_self: [어린새인물]\nmodels_not_this: [새인물들]\n---\n")
	r, err := rules.Load(e.root)
	if err != nil {
		t.Fatal(err)
	}
	sum := &Summary{
		RawTag:                tag2,
		NewSpeakers:           []string{"새NPC", "새인물", "새인물들", "어린새인물"},
		NewFilesDefaultFamily: []string{"Misc.json", "Skills_New.json"},
		FrozenChanged:         []string{"BgmLyrics/L.json|/dataList/0/content"},
	}

	got := sum.Unanswered(r)

	if want := []string{"새NPC"}; !reflect.DeepEqual(got.NewSpeakers, want) {
		t.Errorf("NewSpeakers = %q, want %q", got.NewSpeakers, want)
	}
	if want := []string{"Misc.json"}; !reflect.DeepEqual(got.NewFilesDefaultFamily, want) {
		t.Errorf("NewFilesDefaultFamily = %q, want %q (Skills_New.json is of the skill family)", got.NewFilesDefaultFamily, want)
	}
	if got.RawTag != tag2 || !reflect.DeepEqual(got.FrozenChanged, sum.FrozenChanged) {
		t.Errorf("Unanswered = %+v, want the rest of the summary as it is", got)
	}
	if len(sum.NewSpeakers) != 4 || len(sum.NewFilesDefaultFamily) != 2 {
		t.Errorf("Unanswered changed the summary: %+v", sum)
	}

	// Answered in full: empty lists, not nil ones.
	all := (&Summary{NewSpeakers: []string{"새인물"}, NewFilesDefaultFamily: []string{"Skills_New.json"}}).Unanswered(r)
	if all.NewSpeakers == nil || len(all.NewSpeakers) != 0 || all.NewFilesDefaultFamily == nil || len(all.NewFilesDefaultFamily) != 0 {
		t.Errorf("all answered = %q, %q; want two empty lists", all.NewSpeakers, all.NewFilesDefaultFamily)
	}
	// No plan stays no plan; no rules answer nothing.
	if (*Summary)(nil).Unanswered(r) != nil {
		t.Error("nil summary: want nil")
	}
	if none := sum.Unanswered(nil); !reflect.DeepEqual(none.NewSpeakers, sum.NewSpeakers) || !reflect.DeepEqual(none.NewFilesDefaultFamily, sum.NewFilesDefaultFamily) {
		t.Errorf("nil rules = %q, %q; want everything", none.NewSpeakers, none.NewFilesDefaultFamily)
	}
}

// Of two adjustments for one unit, the one whose key still holds the text
// wins over one that moved there, and of equals the later one in file order;
// the others are listed as expired and queue nothing (spec 11.1, R11).
func TestPlanAdjustmentCollisions(t *testing.T) {
	e := newPlanEnv(t)
	const t0, t1 = "첫 번째 설명입니다", "두 번째 설명입니다"
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": t0}, obj{"id": 2, "desc": t1})})
	e.seed([]store.Record{translated(descKey("Skills_A.json", 0), t0, "第一個說明"), translated(descKey("Skills_A.json", 1), t1, "第二個說明")}, nil)
	e.rule("rules/adjustments/2026-11-01-a.yaml", adjustment(descKey("Skills_A.json", 0), t0, "甲"))
	// Its key holds nothing, but the text is at /dataList/0/desc: moved there.
	e.rule("rules/adjustments/2026-11-02-b.yaml", adjustment(descKey("Skills_A.json", 7), t0, "乙")+adjustment(descKey("Skills_A.json", 1), t1, "丙"))
	e.rule("rules/adjustments/2026-11-03-c.yaml", adjustment(descKey("Skills_A.json", 1), t1, "丁"))

	sum := e.run("")

	recs := e.records()
	if got := recs[descKey("Skills_A.json", 0)]; got.ZH != "甲" || got.Batch != "adjustment:2026-11-01-a.yaml" {
		t.Errorf("/dataList/0 = %+v, want the applied adjustment 甲", got)
	}
	if got := recs[descKey("Skills_A.json", 1)]; got.ZH != "丁" || got.Batch != "adjustment:2026-11-03-c.yaml" {
		t.Errorf("/dataList/1 = %+v, want the later adjustment 丁", got)
	}
	// 乙 lost the unit it moved to (/dataList/0), so that is its unit.
	want := AdjustmentSummary{
		Applied: 2, Moved: []MovedKey{}, Expired: []string{descKey("Skills_A.json", 1), descKey("Skills_A.json", 7)},
		ExpiredUnits: map[string]string{descKey("Skills_A.json", 7): descKey("Skills_A.json", 0)},
	}
	if !reflect.DeepEqual(sum.Adjustments, want) {
		t.Errorf("Adjustments = %+v, want %+v", sum.Adjustments, want)
	}
	if p := e.pending(); len(p) != 0 {
		t.Errorf("pending = %v, want nothing queued", p)
	}
}

// The field rules and the frozen files come before the adjustments (spec
// 8.2, R13): an adjustment of a unit that is copied, or of a frozen unit that
// has a translation, is not applied and is listed as expired. A frozen unit
// without one takes the adjustment, and keeps it.
func TestPlanAdjustmentsYieldToFieldRulesAndFrozenFiles(t *testing.T) {
	e := newPlanEnv(t)
	const bgm = "BgmLyrics/L.json"
	keyField, lyric, bare := at("Skills_A.json", "/dataList/0/key"), at(bgm, "/dataList/0/content"), at(bgm, "/dataList/1/content")
	e.snapshot(map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "key": "SLASH"}),
		bgm:             dataList(obj{"id": 1, "content": "노래 가사"}, obj{"id": 2, "content": "다른 가사"}),
	})
	lyricRec := store.Record{Key: lyric, KRSha: units.KRSha("노래 가사"), ZH: "歌詞", Origin: store.OriginParatranz, Since: tag1}
	e.seed([]store.Record{copied(keyField, "SLASH"), lyricRec}, []store.PendingItem{{Key: bare, Reason: ReasonNew}})
	e.rule("rules/adjustments/2026-11-01-a.yaml",
		adjustment(keyField, "SLASH", "斬擊")+adjustment(lyric, "노래 가사", "新歌詞")+adjustment(bare, "다른 가사", "另一段歌詞"))

	for run := 1; run <= 2; run++ {
		sum := e.run("")
		recs := e.records()
		if got := recs[keyField]; got.Origin != store.OriginCopy || got.ZH != "SLASH" {
			t.Errorf("run %d: copied unit = %+v, want the copy kept", run, got)
		}
		if got := recs[lyric]; !reflect.DeepEqual(got, lyricRec) {
			t.Errorf("run %d: frozen unit = %+v, want its translation kept", run, got)
		}
		if got := recs[bare]; got.Origin != store.OriginHuman || got.ZH != "另一段歌詞" {
			t.Errorf("run %d: frozen unit without a translation = %+v, want the adjustment", run, got)
		}
		want := AdjustmentSummary{Applied: 1, Moved: []MovedKey{}, Expired: []string{lyric, keyField}}
		if !reflect.DeepEqual(sum.Adjustments, want) {
			t.Errorf("run %d: Adjustments = %+v, want %+v", run, sum.Adjustments, want)
		}
		if p := e.pending(); len(p) != 0 {
			t.Errorf("run %d: pending = %v, want nothing queued", run, p)
		}
	}
}

// A copy is no translation, in a frozen file too (spec 8.2, step 2): a unit
// the field rules translate now, which has the copy record of when they did
// not, goes the usual way. With no other source it is queued as new, and the
// copy goes.
func TestPlanFrozenCopyIsNotATranslation(t *testing.T) {
	e := newPlanEnv(t)
	const bgm = "BgmLyrics/L.json"
	lyric := at(bgm, "/dataList/0/content")
	e.snapshot(map[string]string{bgm: dataList(obj{"id": 1, "content": "노래 가사"})})
	e.seed([]store.Record{copied(lyric, "노래 가사")}, nil)

	sum := e.run("")

	if rec, has := e.records()[lyric]; has {
		t.Errorf("the frozen unit has the record %+v, want the copy gone", rec)
	}
	if want := map[string]store.PendingItem{lyric: {Key: lyric, Reason: ReasonNew}}; !reflect.DeepEqual(e.pending(), want) {
		t.Errorf("pending = %v, want %v", e.pending(), want)
	}
	if sum.Pending != 1 {
		t.Errorf("Pending = %d, want 1", sum.Pending)
	}

	e.again()
}

// A rewrite never changes a frozen file (R14), and a text that would break the
// rules for a new translation stays as it was.
func TestPlanRewriteSkipsFrozenFilesAndRefusedText(t *testing.T) {
	e := newPlanEnv(t)
	const bgm = "BgmLyrics/L.json"
	e.snapshot(map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": "피해 2배"}),
		bgm:             dataList(obj{"id": 1, "desc": "노래 2배"}),
	})
	e.seed([]store.Record{translated(descKey("Skills_A.json", 0), "피해 2배", "傷害2倍"), translated(descKey(bgm, 0), "노래 2배", "歌2倍")}, nil)
	e.rule("rules/rewrite/2026-11-01-space.yaml", "reason: 加空格\nfiles: [\"Skills*\", \"BgmLyrics/**\"]\npattern: '(\\d)倍'\nreplace: '${1} 倍'\n")
	e.rule("rules/rewrite/2026-11-02-hangul.yaml", "reason: 壞的改寫\nfiles: [\"Skills*\"]\npattern: '傷害'\nreplace: '피해'\n")

	sum := e.run("")

	recs := e.records()
	if got := recs[descKey("Skills_A.json", 0)].ZH; got != "傷害2 倍" {
		t.Errorf("Skills_A zh = %q, want 傷害2 倍 (the first file applied, the second refused)", got)
	}
	if got := recs[descKey(bgm, 0)].ZH; got != "歌2倍" {
		t.Errorf("frozen zh = %q, want 歌2倍 unchanged", got)
	}
	want := []Applied{{ID: "2026-11-01-space", Units: 1}, {ID: "2026-11-02-hangul", Units: 0}}
	if !reflect.DeepEqual(sum.RewriteApplied, want) {
		t.Errorf("RewriteApplied = %+v, want %+v", sum.RewriteApplied, want)
	}
	if got := e.applied().Rewrite; !reflect.DeepEqual(got, []string{"2026-11-01-space", "2026-11-02-hangul"}) {
		t.Errorf("applied rewrite ids = %q, want both", got)
	}
}

// A rewrite reaches the queue too: a pending item of a unit whose record it
// rewrites, and that shows the record's old text as its previous translation,
// shows the new text, so that the translation made from it keeps the rewrite.
// An item whose previous translation is another text keeps it.
func TestPlanRewriteUpdatesPendingPrevZH(t *testing.T) {
	e := newPlanEnv(t)
	a, b := descKey("Skills_A.json", 0), descKey("Skills_A.json", 1)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": "피해량이 2배 증가한다"}, obj{"id": 2, "desc": "적에게 2배 피해를 준다"})})
	e.seed([]store.Record{
		translated(a, "피해량이 2배 증가한다", "傷害增加2倍"),
		translated(b, "적에게 2배 피해를 준다", "對敵人造成2倍傷害"),
	}, []store.PendingItem{
		{Key: a, Reason: "requeue", PrevZH: "傷害增加2倍", Hint: "語氣"},
		{Key: b, Reason: "requeue", PrevZH: "對敵人造成兩倍傷害", Hint: "語氣"},
	})
	e.rule("rules/rewrite/2026-11-01-space.yaml", "reason: 加空格\nfiles: [\"Skills*\"]\npattern: '(2)(倍)'\nreplace: '$1 $2'\n")

	sum := e.run("")

	recs := e.records()
	if recs[a].ZH != "傷害增加2 倍" || recs[b].ZH != "對敵人造成2 倍傷害" {
		t.Errorf("records = %q and %q, want both rewritten", recs[a].ZH, recs[b].ZH)
	}
	want := map[string]store.PendingItem{
		a: {Key: a, Reason: "requeue", PrevZH: "傷害增加2 倍", Hint: "語氣"},
		b: {Key: b, Reason: "requeue", PrevZH: "對敵人造成兩倍傷害", Hint: "語氣"},
	}
	if got := e.pending(); !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %v\nwant %v", got, want)
	}
	if want := []Applied{{ID: "2026-11-01-space", Units: 2}}; !reflect.DeepEqual(sum.RewriteApplied, want) {
		t.Errorf("RewriteApplied = %+v, want %+v", sum.RewriteApplied, want)
	}

	e.again()
}

// A unit the field rules translate only because translate_identical lists its
// file and field (fields.Decision.IdenticalExempt) keeps the copy record of its
// KR text from when it was not translated (spec §9, step 4): that copy is what
// shipped, and it is not queued. A copy record of another KR text of such a
// unit goes and the unit is queued, as is the copy record of a unit that is
// translated for any other reason.
func TestPlanKeepsTheCopyOfAnIdenticalExemptUnit(t *testing.T) {
	e := newPlanEnv(t)
	e.rule("rules/fields.manual.yaml", testFieldRules+"translate_identical: [{file_glob: 'ScenarioModelCodes*', field: name, pattern: '\\p{L}'}]\n")
	const smc = "ScenarioModelCodes-AutoCreated.json"
	names := dataList(obj{"id": "a", "name": "UNGEZIEFER KAISER"}, obj{"id": "b", "name": "UNGEZIEFER KAISER"})
	e.snapshotLangs(
		map[string]string{smc: names, "Skills_A.json": dataList(obj{"id": 1, "desc": "피해를 준다"})},
		map[string]string{smc: names},
		map[string]string{smc: names},
	)
	same, other, desc := at(smc, "/dataList/0/name"), at(smc, "/dataList/1/name"), descKey("Skills_A.json", 0)
	kept := copied(same, "UNGEZIEFER KAISER")
	e.seed([]store.Record{kept, copied(other, "UNGEZIEFER"), copied(desc, "피해를 준다")}, nil)

	sum := e.run("")

	recs := e.records()
	if got := recs[same]; !reflect.DeepEqual(got, kept) {
		t.Errorf("exempt unit record = %+v, want the copy kept unchanged %+v", got, kept)
	}
	for _, key := range []string{other, desc} {
		if rec, has := recs[key]; has {
			t.Errorf("%s has the record %+v, want the copy gone", key, rec)
		}
	}
	want := map[string]store.PendingItem{
		other: {Key: other, Reason: ReasonNew},
		desc:  {Key: desc, Reason: ReasonNew},
	}
	if got := e.pending(); !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %v\nwant %v", got, want)
	}
	if sum.Pending != 2 {
		t.Errorf("Pending = %d, want 2", sum.Pending)
	}

	e.again()
}

// A unit the field rules translate and that has no translation of its KR text
// is queued (spec 8.2, step 6), and a copy is no translation: it goes.
func TestPlanQueuesUnitsWithoutASource(t *testing.T) {
	e := newPlanEnv(t)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "name": "베기", "desc": "피해를 준다"})})
	desc, name := descKey("Skills_A.json", 0), at("Skills_A.json", "/dataList/0/name")
	e.seed([]store.Record{copied(desc, "피해를 준다")}, nil) // the field rules once skipped desc

	sum := e.run("")

	if rec, has := e.records()[desc]; has {
		t.Errorf("copy record %+v kept for a unit the field rules translate", rec)
	}
	pending := e.pending()
	for _, key := range []string{desc, name} {
		if it := pending[key]; it.Reason != ReasonNew {
			t.Errorf("%s pending = %+v, want a new item", key, it)
		}
	}
	if sum.Pending != 2 {
		t.Errorf("Pending = %d, want 2", sum.Pending)
	}
}

// Without a transition the plan takes the records as they are (the state may
// come from a build or a bootstrap of this snapshot). One made from another
// KR text than its unit has now, with no pending item, is queued as
// kr-changed with its text as the previous translation, as a transition would
// have queued it, and not as new. A unit that is queued keeps its item.
func TestPlanStaleRecordQueuesKRChanged(t *testing.T) {
	e := newPlanEnv(t)
	stale, queued := descKey("Skills_A.json", 0), descKey("Skills_A.json", 1)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": "적에게 큰 피해를 준다"}, obj{"id": 2, "desc": "아군을 크게 치유한다"})})
	item := store.PendingItem{Key: queued, Reason: ReasonNew, Hint: "語氣"}
	e.seed([]store.Record{
		translated(stale, "적에게 피해를 준다", "對敵人造成傷害"),
		translated(queued, "아군을 치유한다", "治療友軍"),
	}, []store.PendingItem{item})

	sum := e.run("")

	if sum.PrevRawTag != sum.RawTag {
		t.Fatalf("plan of %s from %s, want no transition", sum.RawTag, sum.PrevRawTag)
	}
	want := map[string]store.PendingItem{
		stale:  {Key: stale, Reason: ReasonKRChanged, PrevZH: "對敵人造成傷害"},
		queued: item,
	}
	if got := e.pending(); !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %v\nwant %v", got, want)
	}

	e.again()
}

// A translation reused for another unit keeps the raw tag it was written at.
func TestReuseKeepsWritten(t *testing.T) {
	e := newPlanEnv(t)
	const kr = "적을 공격합니다 아주 길게 같은 문장"
	a, b := descKey("Skills_A.json", 0), descKey("Skills_B.json", 0)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": kr})})
	src := translated(a, kr, "攻擊敵人，非常長")
	src.Origin, src.Written = store.OriginClaude, "raw-a"
	e.seed([]store.Record{src}, nil)
	e.snapshot(map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": kr}),
		"Skills_B.json": dataList(obj{"id": 1, "desc": kr}),
	})

	if sum := e.run(tag1); sum.Reused != 1 {
		t.Fatalf("Reused = %d, want 1", sum.Reused)
	}
	if got := e.records()[b]; got.Batch != "reuse:"+a || got.Written != "raw-a" {
		t.Errorf("reused record = %+v, want it reused from %s with Written raw-a", got, a)
	}
}

// A reuse source without a Written tag (not made by Submit) leaves it empty.
func TestReuseWithoutWritten(t *testing.T) {
	e := newPlanEnv(t)
	const kr = "적을 공격합니다 아주 길게 같은 문장"
	a, b := descKey("Skills_A.json", 0), descKey("Skills_B.json", 0)
	e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "desc": kr})})
	src := translated(a, kr, "攻擊敵人，非常長")
	src.Origin = store.OriginParatranz
	e.seed([]store.Record{src}, nil)
	e.snapshot(map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": kr}),
		"Skills_B.json": dataList(obj{"id": 1, "desc": kr}),
	})

	if sum := e.run(tag1); sum.Reused != 1 {
		t.Fatalf("Reused = %d, want 1", sum.Reused)
	}
	if got := e.records()[b]; got.Batch != "reuse:"+a || got.Written != "" {
		t.Errorf("reused record = %+v, want it reused from %s with Written empty", got, a)
	}
}

// runNames plans like run, with fields as the name fields.
func (e *planEnv) runNames(buildRawTag string, fields ...string) *Summary {
	e.t.Helper()
	in := e.inputs(buildRawTag)
	in.NameFields = fields
	sum, err := Run(in)
	if err != nil {
		e.t.Fatal(err)
	}
	return sum
}

func paratranz(key, kr, zh string) store.Record {
	r := translated(key, kr, zh)
	r.Origin = store.OriginParatranz
	return r
}

func nameFixture(e *planEnv) string {
	e.t.Helper()
	tag := e.snapshotLangs(
		map[string]string{"Skills_A.json": dataList(obj{"id": 1, "name": "이름하나"}, obj{"id": 2, "desc": "설명입니다 설명입니다"})},
		map[string]string{"Skills_A.json": dataList(obj{"id": 1, "name": "Name One"}, obj{"id": 2, "desc": "Desc"})},
		map[string]string{"Skills_A.json": dataList(obj{"id": 1, "name": "名前一"}, obj{"id": 2, "desc": "説明"})},
	)
	e.seed([]store.Record{
		paratranz(at("Skills_A.json", "/dataList/0/name"), "이름하나", "名稱一"),
		paratranz(descKey("Skills_A.json", 1), "설명입니다 설명입니다", "說明"),
	}, nil)
	return tag
}

func TestPlanWritesNameTable(t *testing.T) {
	e := newPlanEnv(t)
	tag := nameFixture(e)
	sum := e.runNames("", "name")
	tab, err := existing.LoadTable(e.store())
	if err != nil || tab == nil {
		t.Fatalf("LoadTable = %v, %v", tab, err)
	}
	if tab.RawTag != tag || len(tab.Names) != 1 || tab.Names[0].KR != "이름하나" {
		t.Fatalf("table = %+v, want one name 이름하나 of %s", tab, tag)
	}
	v := tab.Names[0].Variants[0]
	if v.JP != "名前一" || v.EN != "Name One" || v.Renderings[0].ZH != "名稱一" {
		t.Errorf("variant = %+v, want JP 名前一, EN Name One, ZH 名稱一", v)
	}
	if n := sum.NameTable; !n.Built || n.RawTag != tag || n.Names != 1 {
		t.Errorf("NameTable = %+v, want built, 1 name", n)
	}
	if !strings.Contains(sum.String(), "name table "+tag+": built, 1 names, 0 same texts") {
		t.Errorf("String() lacks the name table line:\n%s", sum.String())
	}
}

func TestPlanKeepsNameTableOfSameRawTag(t *testing.T) {
	e := newPlanEnv(t)
	nameFixture(e)
	first := e.runNames("", "name")
	path := filepath.Join(e.twRoot, ".meta", "names.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stPath := filepath.Join(e.twRoot, ".meta", "same-text.json")
	stBefore, err := os.ReadFile(stPath)
	if err != nil {
		t.Fatal(err)
	}
	key := at("Skills_A.json", "/dataList/0/name")
	recs := e.records()
	rec := recs[key]
	rec.ZH = "別名"
	recs[key] = rec
	if err := e.store().SaveRecords(recs); err != nil {
		t.Fatal(err)
	}
	second := e.runNames("", "name")
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Errorf("names.json changed within one raw tag:\n%s\n%s", before, after)
	}
	if stAfter, err := os.ReadFile(stPath); err != nil || string(stAfter) != string(stBefore) {
		t.Errorf("same-text.json changed within one raw tag (%v):\n%s\n%s", err, stBefore, stAfter)
	}
	if second.NameTable.Built || second.NameTable.Names != first.NameTable.Names {
		t.Errorf("NameTable = %+v, want kept with %d names", second.NameTable, first.NameTable.Names)
	}
	if !strings.Contains(second.String(), "name table "+second.RawTag+": kept, 1 names") {
		t.Errorf("String() lacks the kept line:\n%s", second.String())
	}
}

func TestPlanRebuildsNameTableForNewRawTag(t *testing.T) {
	e := newPlanEnv(t)
	nameFixture(e)
	e.runNames("", "name")
	tag2 := e.snapshot(map[string]string{"Skills_A.json": dataList(obj{"id": 1, "name": "이름하나"}, obj{"id": 2, "desc": "설명입니다 설명입니다"})})
	sum := e.runNames("", "name")
	tab, err := existing.LoadTable(e.store())
	if err != nil || tab == nil {
		t.Fatalf("LoadTable = %v, %v", tab, err)
	}
	if tab.RawTag != tag2 || !sum.NameTable.Built {
		t.Errorf("table raw tag = %s, built = %v, want %s rebuilt", tab.RawTag, sum.NameTable.Built, tag2)
	}
}

func TestPlanWritesNamesWhenMissingForPlannedRawTag(t *testing.T) {
	e := newPlanEnv(t)
	nameFixture(e)
	e.runNames("", "name")
	for _, f := range []string{"names.json", "same-text.json"} {
		if err := os.Remove(filepath.Join(e.twRoot, ".meta", f)); err != nil {
			t.Fatal(err)
		}
	}
	recs, pending := e.records(), e.pending()
	e.runNames("", "name")
	for _, f := range []string{"names.json", "same-text.json"} {
		if _, err := os.Stat(filepath.Join(e.twRoot, ".meta", f)); err != nil {
			t.Errorf("%s was not written again: %v", f, err)
		}
	}
	if !reflect.DeepEqual(e.records(), recs) || !reflect.DeepEqual(e.pending(), pending) {
		t.Error("writing the missing files changed the records or the queue")
	}
}

func TestPlanWritesSameTextIndex(t *testing.T) {
	e := newPlanEnv(t)
	const (
		long  = "열 글자가 넘는 같은 문장입니다" // 10 runes or more
		nine  = "아홉글자짜리문장이"         // 9 runes
		alone = "한 군데에만 있는 긴 문장입니다"
		fresh = "아직 아무도 번역하지 않은 문장" // translated nowhere
	)
	tag := e.snapshot(map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": long}, obj{"id": 2, "desc": nine}, obj{"id": 3, "desc": alone}, obj{"id": 4, "desc": fresh}),
		"Skills_B.json": dataList(obj{"id": 1, "help": long}, obj{"id": 2, "help": nine}, obj{"id": 3, "help": fresh}),
	})
	e.seed([]store.Record{
		translated(descKey("Skills_A.json", 0), long, "超過十個字的相同句子"),
		translated(descKey("Skills_A.json", 1), nine, "九字"),
		translated(descKey("Skills_A.json", 2), alone, "只有一處"),
	}, nil)
	sum := e.runNames("")
	idx, err := existing.LoadSameText(e.store())
	if err != nil || idx == nil {
		t.Fatalf("LoadSameText = %v, %v", idx, err)
	}
	if idx.RawTag != tag {
		t.Errorf("RawTag = %s, want %s", idx.RawTag, tag)
	}
	// Each sentence is in two groups (desc and help); the index holds their
	// units, translated or not.
	for kr, entry := range map[string][2]int{long: {0, 0}, fresh: {3, 2}} { // its entries in A and B
		want := []existing.SameGroup{
			{Group: "skill|desc|", Keys: []string{descKey("Skills_A.json", entry[0])}},
			{Group: "skill|help|", Keys: []string{at("Skills_B.json", fmt.Sprintf("/dataList/%d/help", entry[1]))}},
		}
		if gs := idx.Texts[kr]; !reflect.DeepEqual(gs, want) {
			t.Errorf("Texts[%q] = %+v, want %+v", kr, gs, want)
		}
	}
	for _, kr := range []string{nine, alone} {
		if rs, ok := idx.Texts[kr]; ok {
			t.Errorf("%q is in the index: %+v", kr, rs)
		}
	}
	if sum.NameTable.SameTexts != 2 {
		t.Errorf("SameTexts = %d, want 2", sum.NameTable.SameTexts)
	}
}

// A short text is in the index under its KR, JP and EN, one group a file:
// two files whose three languages agree are two groups of one entry, and a
// file whose EN differs is an entry of its own, which one group does not make.
func TestPlanIndexesShortTextsByTheirThreeLanguages(t *testing.T) {
	e := newPlanEnv(t)
	const nine = "아홉글자짜리문장이" // 9 runes
	kr := map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": nine}),
		"Skills_B.json": dataList(obj{"id": 1, "desc": nine}),
		"Skills_C.json": dataList(obj{"id": 1, "desc": nine}),
	}
	en := map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": "Nine"}),
		"Skills_B.json": dataList(obj{"id": 1, "desc": "Nine"}),
		"Skills_C.json": dataList(obj{"id": 1, "desc": "Other"}),
	}
	jp := map[string]string{
		"Skills_A.json": dataList(obj{"id": 1, "desc": "九"}),
		"Skills_B.json": dataList(obj{"id": 1, "desc": "九"}),
		"Skills_C.json": dataList(obj{"id": 1, "desc": "九"}),
	}
	e.snapshotLangs(kr, en, jp)
	e.runNames("")
	idx, err := existing.LoadSameText(e.store())
	if err != nil || idx == nil {
		t.Fatalf("LoadSameText = %v, %v", idx, err)
	}
	want := []existing.SameGroup{
		{Group: "skill|desc||Skills_A.json", Keys: []string{descKey("Skills_A.json", 0)}},
		{Group: "skill|desc||Skills_B.json", Keys: []string{descKey("Skills_B.json", 0)}},
	}
	if gs := idx.Texts[nine+"\x00九\x00Nine"]; !reflect.DeepEqual(gs, want) {
		t.Errorf("the short text: %+v, want %+v", gs, want)
	}
	if gs, ok := idx.Texts[nine+"\x00九\x00Other"]; ok {
		t.Errorf("the file whose EN differs is in the index: %+v", gs)
	}
	if gs, ok := idx.Texts[nine]; ok {
		t.Errorf("the short text is in the index by its KR alone: %+v", gs)
	}
}

// Each of the two files is kept or made on its own.
func TestPlanKeepsOneOfTheTwoFilesAndRebuildsTheOther(t *testing.T) {
	for _, tc := range []struct{ gone, kept string }{{"same-text.json", "names.json"}, {"names.json", "same-text.json"}} {
		t.Run("without "+tc.gone, func(t *testing.T) {
			e := newPlanEnv(t)
			nameFixture(e)
			e.runNames("", "name")
			meta := filepath.Join(e.twRoot, ".meta")
			before, err := os.ReadFile(filepath.Join(meta, tc.kept))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(filepath.Join(meta, tc.gone)); err != nil {
				t.Fatal(err)
			}
			sum := e.runNames("", "name")
			after, err := os.ReadFile(filepath.Join(meta, tc.kept))
			if err != nil || string(after) != string(before) {
				t.Errorf("%s changed (%v):\n%s\n%s", tc.kept, err, before, after)
			}
			if _, err := os.Stat(filepath.Join(meta, tc.gone)); err != nil {
				t.Errorf("%s was not made again: %v", tc.gone, err)
			}
			if !sum.NameTable.Built {
				t.Error("Built = false, want true: one file was made")
			}
		})
	}
}

// Only a record of the KR text there is now, made by a translation, counts.
// The same-text index holds units, not records: it has every group, and the
// records are judged (existing.Usable) when a batch reads them.
func TestPlanLeavesUnusableRecordsOutOfTheTable(t *testing.T) {
	e := newPlanEnv(t)
	const long = "열 글자가 넘는 같은 문장입니다"
	kr := map[string]string{
		"Skills_A.json": dataList(
			obj{"id": 1, "name": "좋은이름", "desc": long},
			obj{"id": 2, "name": "낡은이름"},
			obj{"id": 3, "name": "검토이름"},
			obj{"id": 4, "name": "대체이름"},
			obj{"id": 5, "name": "복사이름"},
		),
		"Skills_B.json": dataList(obj{"id": 1, "help": long, "tip": long, "note": long, "label": long}),
	}
	e.snapshot(kr)
	name := func(i int) string { return at("Skills_A.json", fmt.Sprintf("/dataList/%d/name", i)) }
	stale := paratranz(name(1), "낡은이름", "舊名")
	stale.KRSha = units.KRSha("예전이름")
	review := paratranz(name(2), "검토이름", "待審名")
	review.Flags = []string{store.FlagNeedsReview}
	fallback := paratranz(name(3), "대체이름", "代替名")
	fallback.Origin = store.OriginFallback
	cp := paratranz(name(4), "복사이름", "複製名")
	cp.Origin = store.OriginCopy
	sentence := func(field, zh string, edit func(*store.Record)) store.Record {
		r := paratranz(at("Skills_B.json", "/dataList/0/"+field), long, zh)
		if edit != nil {
			edit(&r)
		}
		return r
	}
	e.seed([]store.Record{
		paratranz(name(0), "좋은이름", "好名"), stale, review, fallback, cp,
		paratranz(descKey("Skills_A.json", 0), long, "好句"),
		sentence("help", "舊句", func(r *store.Record) { r.KRSha = units.KRSha("예전 문장") }),
		sentence("tip", "待審句", func(r *store.Record) { r.Flags = []string{store.FlagNeedsReview} }),
		sentence("note", "代替句", func(r *store.Record) { r.Origin = store.OriginFallback }),
		sentence("label", "複製句", func(r *store.Record) { r.Origin = store.OriginCopy }),
	}, nil)
	e.runNames("", "name")

	tab, err := existing.LoadTable(e.store())
	if err != nil || tab == nil {
		t.Fatalf("LoadTable = %v, %v", tab, err)
	}
	if len(tab.Names) != 1 || tab.Names[0].KR != "좋은이름" {
		t.Errorf("names = %+v, want only 좋은이름", tab.Names)
	}
	idx, err := existing.LoadSameText(e.store())
	if err != nil || idx == nil {
		t.Fatalf("LoadSameText = %v, %v", idx, err)
	}
	if gs := idx.Texts[long]; len(gs) != 5 {
		t.Errorf("Texts[long] = %+v, want the five groups", gs)
	}
	recs := e.records()
	zhOf := func(key string) (string, bool) {
		r, ok := recs[key]
		return r.ZH, ok && existing.Usable(r, long)
	}
	if rs := idx.For(long, "", zhOf); len(rs) != 1 || rs[0].ZH != "好句" {
		t.Errorf("For(long) = %+v, want only the usable 好句", rs)
	}
}

// A rewrite that puts <rubycustomize> into a unit is held to the whitelist
// with the position of that unit: it lands in a teller and is refused in a
// content.
func TestApplyRewritesKeepsRubyCustomizeInTheWhitelist(t *testing.T) {
	e := newPlanEnv(t)
	const f = "StoryData/S1.json"
	teller, content := at(f, "/dataList/0/teller"), at(f, "/dataList/1/content")
	e.snapshot(map[string]string{f: dataList(obj{"id": 1, "teller": "요시히데"}, obj{"id": 2, "content": "요시히데"})})
	e.seed([]store.Record{translated(teller, "요시히데", "良秀"), translated(content, "요시히데", "良秀")}, nil)
	e.rule(rules.RubyCustomizeFile, "fields:\n  - files: ['StoryData/**']\n    field: teller\n")
	e.rule("rules/rewrite/2026-11-16-ruby.yaml", "reason: 加注音\nfiles: [\"StoryData/**\"]\npattern: '良秀'\nreplace: '<rubycustomize=ヨシヒデ>良秀</rubycustomize>'\n")

	sum := e.run("")

	recs := e.records()
	if got, want := recs[teller].ZH, "<rubycustomize=ヨシヒデ>良秀</rubycustomize>"; got != want {
		t.Errorf("teller zh = %q, want %q", got, want)
	}
	if got := recs[content].ZH; got != "良秀" {
		t.Errorf("content zh = %q, want 良秀 unchanged: the tag is not allowed there", got)
	}
	if want := []Applied{{ID: "2026-11-16-ruby", Units: 1}}; !reflect.DeepEqual(sum.RewriteApplied, want) {
		t.Errorf("RewriteApplied = %+v, want %+v", sum.RewriteApplied, want)
	}
}

// TestPlanRebuildsNameTableForOtherFields: within one raw tag the table is
// kept, unless names.fields changed; then it is made again for the new fields
// (a "<file>:<field>" entry counts in that file only).
func TestPlanRebuildsNameTableForOtherFields(t *testing.T) {
	e := newPlanEnv(t)
	tag := e.snapshotLangs(
		map[string]string{
			"Skills_A.json":     dataList(obj{"id": 1, "name": "이름하나"}),
			"UnitKeyword.json":  dataList(obj{"id": "a", "content": "료.고.파"}),
			"OtherKeyword.json": dataList(obj{"id": "b", "content": "다른 내용"}),
		},
		map[string]string{
			"Skills_A.json":     dataList(obj{"id": 1, "name": "Name One"}),
			"UnitKeyword.json":  dataList(obj{"id": "a", "content": "R.B."}),
			"OtherKeyword.json": dataList(obj{"id": "b", "content": "Other"}),
		},
		map[string]string{
			"Skills_A.json":     dataList(obj{"id": 1, "name": "名前一"}),
			"UnitKeyword.json":  dataList(obj{"id": "a", "content": "りょ・ミ・パ"}),
			"OtherKeyword.json": dataList(obj{"id": "b", "content": "他"}),
		},
	)
	e.seed([]store.Record{
		paratranz(at("Skills_A.json", "/dataList/0/name"), "이름하나", "名稱一"),
		paratranz(at("UnitKeyword.json", "/dataList/0/content"), "료.고.파", "良．派"),
		paratranz(at("OtherKeyword.json", "/dataList/0/content"), "다른 내용", "其他內容"),
	}, nil)
	e.runNames("", "name")
	second := e.runNames("", "name", "UnitKeyword.json:content")
	tab, err := existing.LoadTable(e.store())
	if err != nil || tab == nil {
		t.Fatalf("LoadTable = %v, %v", tab, err)
	}
	var krs []string
	for _, n := range tab.Names {
		krs = append(krs, n.KR)
	}
	if want := []string{"료.고.파", "이름하나"}; !reflect.DeepEqual(krs, want) || tab.RawTag != tag {
		t.Errorf("names = %v of %s, want %v of %s", krs, tab.RawTag, want, tag)
	}
	if !second.NameTable.Built {
		t.Errorf("NameTable = %+v, want built again for the new fields", second.NameTable)
	}
}
