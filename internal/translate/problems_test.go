package translate

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReadProblems(t *testing.T) {
	path := filepath.Join(t.TempDir(), "problems.md")
	if got, err := ReadProblems(path, nil); got != nil || err != nil {
		t.Errorf("a file that is not there: %q, %v, want nothing", got, err)
	}
	text := "- 甲\r\n\r\n* 乙\n  乙的說明\n丙\n  - 丁\n"
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadProblems(path, nil)
	if want := []string{"甲", "乙 乙的說明", "丙", "丁"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("ReadProblems = %q, %v, want %q", got, err, want)
	}
	got, err = ReadProblems(path, []string{"甲", "丙"})
	if want := []string{"乙 乙的說明", "丁"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("without the known ones = %q, %v, want %q", got, err, want)
	}
	if _, err := ReadProblems(t.TempDir(), nil); err == nil {
		t.Error("a file that cannot be read gives no error")
	}
}
