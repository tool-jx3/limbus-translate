package rules

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/tool-jx3/limbus-translate/internal/config"
	"github.com/tool-jx3/limbus-translate/internal/rubyx"
	"github.com/tool-jx3/limbus-translate/internal/units"
	"gopkg.in/yaml.v3"
)

// RubyCustomizeFile lists where a translator may write <rubycustomize> and
// the style of the conversion, relative to the repo root. It is optional:
// without it no position is allowed.
const RubyCustomizeFile = "rules/ruby-customize.yaml"

// RubyCustomize is the content of RubyCustomizeFile.
type RubyCustomize struct {
	// Size is the font size of the reading, such as 50%.
	Size string `yaml:"size"`
	// VOffset is how far the reading is raised, such as 1em.
	VOffset string `yaml:"voffset"`
	// Fields are the allowed positions.
	Fields []RubyField `yaml:"fields"`
}

// RubyField allows a unit field in the files that match one of Files.
type RubyField struct {
	// Files are file patterns (config.MatchAny) over the paths in the pack.
	Files []string `yaml:"files"`
	// Field is the field name of the unit (units.FieldName).
	Field string `yaml:"field"`
	// KR, when it is not empty, narrows the entry to the units whose KR text
	// contains it: one phrase of a file whose other units stay closed.
	KR string `yaml:"kr"`
}

// allows reports whether the entry covers a unit of the field whose KR text
// is kr; the files are the caller's to match.
func (f RubyField) allows(field, kr string) bool {
	return f.Field == field && strings.Contains(kr, f.KR)
}

var (
	rubyTopFields   = map[string]bool{"size": true, "voffset": true, "fields": true}
	rubyEntryFields = map[string]bool{"files": true, "field": true, "kr": true}
)

// parseRubyCustomize decodes the file. unknownTop and unknownEntry hold the
// unknown keys of the file and of each entry of fields.
func parseRubyCustomize(data []byte) (rc RubyCustomize, unknownTop []string, unknownEntry [][]string, err error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return rc, nil, nil, err
	}
	if doc.Kind == 0 { // an empty file
		return rc, nil, nil, nil
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return rc, nil, nil, errors.New("must be a mapping of size, voffset and fields")
	}
	if err := top.Decode(&rc); err != nil {
		return rc, nil, nil, err
	}
	unknownTop = unknownKeys(top, rubyTopFields)
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value != "fields" {
			continue
		}
		for _, n := range top.Content[i+1].Content {
			unknownEntry = append(unknownEntry, unknownKeys(n, rubyEntryFields))
		}
	}
	return rc, unknownTop, unknownEntry, nil
}

// RubyCustomizeAt reports whether <rubycustomize> may be written in the unit
// at pointer (a JSON pointer) of file, whose KR text is kr. An empty pointer is
// no unit.
func (r *Rules) RubyCustomizeAt(file, pointer, kr string) bool {
	if pointer == "" {
		return false
	}
	field := units.FieldName(pointer)
	for _, f := range r.RubyCustomize.Fields {
		if f.allows(field, kr) && config.MatchAny(f.Files, file) {
			return true
		}
	}
	return false
}

// RubyStyle returns the style of the conversion.
func (r *Rules) RubyStyle() (rubyx.Style, error) {
	return rubyx.ParseStyle(r.RubyCustomize.Size, r.RubyCustomize.VOffset)
}

// rubyCustomize checks the whitelist, when there is one: no unknown key,
// a size and voffset that parse, and entries of valid file patterns and a
// field.
func (l *linter) rubyCustomize() {
	if !l.fileExists(RubyCustomizeFile) {
		return
	}
	data, ok := l.read(RubyCustomizeFile)
	if !ok {
		return
	}
	rc, unknownTop, unknownEntry, err := parseRubyCustomize(data)
	if err != nil {
		l.report(RubyCustomizeFile, "must be a mapping of size, voffset and fields: %v", err)
		return
	}
	for _, key := range unknownTop {
		l.report(RubyCustomizeFile, "unknown field %q", key)
	}
	if _, err := rubyx.ParseStyle(rc.Size, rc.VOffset); err != nil {
		l.report(RubyCustomizeFile, "%v", err)
	}
	for i, f := range rc.Fields {
		label := fmt.Sprintf("fields entry %d", i+1)
		if i < len(unknownEntry) {
			for _, key := range unknownEntry[i] {
				l.report(RubyCustomizeFile, "%s: unknown field %q", label, key)
			}
		}
		if len(f.Files) == 0 {
			l.report(RubyCustomizeFile, "%s: files is missing", label)
		}
		for _, p := range f.Files {
			if err := config.ValidPattern(p); err != nil {
				l.report(RubyCustomizeFile, "%s: files %q: %v", label, p, err)
			}
		}
		if strings.TrimSpace(f.Field) == "" {
			l.report(RubyCustomizeFile, "%s: field is missing", label)
		}
	}
}

// LintRubyCustomizeWarnings returns a warning for each entry of the whitelist
// that allows no unit of the KR pack: its files match no file of krFiles (a
// misspelled pattern, or a file the game has dropped), or none of the files
// they match has a unit of its field whose KR text contains its kr, as
// hasUnit(file, field, kr) tells (a misspelled field, or a phrase the game has
// reworded, which would otherwise disable the position without a word).
// krFiles empty means the pack is not at hand, and there are no warnings;
// hasUnit nil leaves the fields unchecked. A file that does not
// parse, and an entry without files or field, are Lint's to report.
func LintRubyCustomizeWarnings(root string, krFiles []string, hasUnit func(file, field, kr string) bool) []LintError {
	if len(krFiles) == 0 {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(RubyCustomizeFile)))
	if err != nil {
		return nil
	}
	rc, _, _, err := parseRubyCustomize(data)
	if err != nil {
		return nil
	}
	var out []LintError
	for i, f := range rc.Fields {
		if len(f.Files) == 0 || hasInvalidPattern(f.Files) {
			continue // Lint reports it
		}
		var matched []string
		for _, k := range krFiles {
			if config.MatchAny(f.Files, k) {
				matched = append(matched, k)
			}
		}
		switch {
		case len(matched) == 0:
			out = append(out, LintError{File: RubyCustomizeFile, Message: fmt.Sprintf("fields entry %d (%s): files %v match no file of the KR pack", i+1, f.Field, f.Files)})
		case hasUnit != nil && strings.TrimSpace(f.Field) != "" && !slices.ContainsFunc(matched, func(k string) bool { return hasUnit(k, f.Field, f.KR) }):
			need := fmt.Sprintf("the field %q", f.Field)
			if f.KR != "" {
				need += fmt.Sprintf(" with %q in its KR text", f.KR)
			}
			out = append(out, LintError{File: RubyCustomizeFile, Message: fmt.Sprintf("fields entry %d: no unit of the %d KR file(s) that files %v match has %s", i+1, len(matched), f.Files, need)})
		}
	}
	return out
}

func hasInvalidPattern(patterns []string) bool {
	for _, p := range patterns {
		if config.ValidPattern(p) != nil {
			return true
		}
	}
	return false
}
