package rules_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tool-jx3/limbus-translate/internal/rules"
)

func TestRubyCustomizeAt(t *testing.T) {
	r := loadRepo(t)
	yes := [][2]string{
		{"ScenarioModelCodes-AutoCreated.json", "/dataList/630/name"},
		{"StoryData/P10916.json", "/dataList/3/teller"},
		{"PersonalityVoiceDlg/Voice_Heathcliff_KumoThumb_10716.json", "/dataList/6/dlg"},
		{"BattleAnnouncerDlg/Announcer_RienSora_54.json", "/dataList/1/dlg"},
		{"BattleSpeechBubbleDlg-a1c9p3.json", "/dataList/275/dlg"},
	}
	no := [][2]string{
		{"ScenarioModelCodes-AutoCreated.json", "/dataList/630/nickName"},
		{"StoryData/S945B.json", "/dataList/47/title"},
		{"StoryData/S945B.json", "/dataList/47/place"},
		{"StoryData/S945B.json", "/dataList/47/content"},
		{"PersonalityVoiceDlg/Voice_Heathcliff_KumoThumb_10716.json", "/dataList/6/desc"},
		{"RPGSystem/rpg-loc-dialogue-common-a1c10p2.json", "/dataList/9/texts/6/text"},
		{"Skills_personality-x1p1c1.json", "/dataList/3/levelList/0/name"},
		{"ScenarioModelCodes-AutoCreated.json", ""},
	}
	for _, c := range yes {
		if !r.RubyCustomizeAt(c[0], c[1], "이상") {
			t.Errorf("%v not allowed", c)
		}
	}
	for _, c := range no {
		if r.RubyCustomizeAt(c[0], c[1], "이상") {
			t.Errorf("%v allowed", c)
		}
	}
	st, err := r.RubyStyle()
	if err != nil || st.Scale != 0.5 || st.VOffset != "1em" {
		t.Errorf("RubyStyle = %v, %v", st, err)
	}
}

// An entry with kr allows only the units whose KR text contains it: the
// other units of the same files and field stay closed.
func TestRubyCustomizeAtByKRText(t *testing.T) {
	r := loadRepo(t)
	for _, c := range []struct {
		file, pointer, kr string
		want              bool
	}{
		{"MainUIText.json", "/dataList/342/content", "이상[理想] 200개를 소모하여 교환하시겠습니까?", true},
		{"MainUIText-a1c10p1.json", "/dataList/24/content", "이상[理想] 200개를 소모하여 각 수감자의 파편을 25개씩 교환하시겠습니까?", true},
		{"MainUIText.json", "/dataList/0/content", "교환하시겠습니까?", false},
		{"TutorialMainUIText.json", "/dataList/0/content", "이상[理想]", false},
		{"Items.json", "/dataList/66/name", "이상 [理想]", false},
	} {
		if got := r.RubyCustomizeAt(c.file, c.pointer, c.kr); got != c.want {
			t.Errorf("%s%s %q: allowed = %v, want %v", c.file, c.pointer, c.kr, got, c.want)
		}
	}
}

func writeRuby(t *testing.T, root, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rules.RubyCustomizeFile))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRubyCustomizeMissingFile(t *testing.T) {
	root := copyRules(t)
	r, err := rules.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if r.RubyCustomizeAt("StoryData/P1.json", "/dataList/0/teller", "이상") {
		t.Error("allowed without the file")
	}
	if errs := rules.Lint(root); len(errs) != 0 {
		t.Errorf("lint without the file: %v", errs)
	}
	if w := rules.LintRubyCustomizeWarnings(root, []string{"Skills.json"}, nil); len(w) != 0 {
		t.Errorf("warnings without the file: %v", w)
	}
}

func TestRubyCustomizeLint(t *testing.T) {
	const good = "size: 50%\nvoffset: 1em\nfields:\n  - files: ['StoryData/**']\n    field: teller\n"
	cases := map[string]string{
		"unknown top key":   good + "extra: 1\n",
		"unknown entry key": good + "  - files: ['A*']\n    field: x\n    other: 1\n",
		"missing files":     good + "  - field: x\n",
		"missing field":     good + "  - files: ['A*']\n",
		"bad size":          "size: 50\nvoffset: 1em\nfields: []\n",
		"bad pattern":       good + "  - files: ['[']\n    field: x\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			root := copyRules(t)
			writeRuby(t, root, content)
			errs := rules.Lint(root)
			if len(errs) != 1 {
				t.Fatalf("errors = %v, want 1", errs)
			}
			if le, ok := errs[0].(rules.LintError); !ok || le.File != rules.RubyCustomizeFile {
				t.Errorf("error = %#v, want one of %s", errs[0], rules.RubyCustomizeFile)
			}
		})
	}
	root := copyRules(t)
	writeRuby(t, root, good)
	if errs := rules.Lint(root); len(errs) != 0 {
		t.Errorf("good file: %v", errs)
	}
}

func TestRubyCustomizeWarnings(t *testing.T) {
	root := copyRules(t)
	data, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rules.RubyCustomizeFile)))
	if err != nil {
		t.Fatal(err)
	}
	writeRuby(t, root, string(data))
	if w := rules.LintRubyCustomizeWarnings(root, []string{"Skills.json"}, nil); len(w) != 6 {
		t.Errorf("warnings = %v, want 6", w)
	}
	shipped := map[string]string{
		"StoryData/P1.json": "teller", "ScenarioModelCodes-A.json": "name", "PersonalityVoiceDlg/a.json": "dlg",
		"BattleAnnouncerDlg/a.json": "dlg", "BattleSpeechBubbleDlg-x.json": "dlg", "MainUIText.json": "content",
	}
	krFiles := slices.Sorted(maps.Keys(shipped))
	has := func(file, field, kr string) bool { return shipped[file] == field }
	if w := rules.LintRubyCustomizeWarnings(root, krFiles, has); len(w) != 0 {
		t.Errorf("warnings = %v, want none", w)
	}
	if w := rules.LintRubyCustomizeWarnings(root, krFiles, nil); len(w) != 0 {
		t.Errorf("warnings without hasField = %v, want none", w)
	}
}

// An entry whose files match KR files none of which has a unit of its field
// (a misspelled field) allows nothing: it gets a warning that names it.
func TestRubyCustomizeWarnsOfAFieldNoUnitHas(t *testing.T) {
	root := copyRules(t)
	writeRuby(t, root, "size: 50%\nvoffset: 1em\nfields:\n"+
		"  - files: ['StoryData/**']\n    field: teller\n"+
		"  - files: ['StoryData/**']\n    field: tellr\n")
	krFiles := []string{"StoryData/P1.json", "StoryData/P2.json"}
	has := func(file, field, kr string) bool { return file == "StoryData/P2.json" && field == "teller" }
	w := rules.LintRubyCustomizeWarnings(root, krFiles, has)
	if len(w) != 1 || w[0].File != rules.RubyCustomizeFile || !strings.Contains(w[0].Message, "fields entry 2") || !strings.Contains(w[0].Message, `"tellr"`) {
		t.Errorf("warnings = %v, want one of fields entry 2 that names tellr", w)
	}
	if w := rules.LintRubyCustomizeWarnings(root, krFiles, nil); len(w) != 0 {
		t.Errorf("warnings without hasField = %v, want none: the files match", w)
	}
}

// An entry whose phrase (kr) no unit of its field contains any more allows
// nothing either, and its warning names the phrase.
func TestRubyCustomizeWarnsOfAPhraseNoUnitHas(t *testing.T) {
	root := copyRules(t)
	writeRuby(t, root, "size: 50%\nvoffset: 1em\nfields:\n"+
		"  - files: ['MainUIText*']\n    field: content\n    kr: 이상\n"+
		"  - files: ['MainUIText*']\n    field: content\n    kr: 저상\n")
	has := func(file, field, kr string) bool { return field == "content" && strings.Contains("이상[理想]", kr) }
	w := rules.LintRubyCustomizeWarnings(root, []string{"MainUIText.json"}, has)
	if len(w) != 1 || !strings.Contains(w[0].Message, "fields entry 2") || !strings.Contains(w[0].Message, "저상") {
		t.Errorf("warnings = %v, want one of fields entry 2 that names its phrase", w)
	}
}
