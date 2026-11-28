package site

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/tool-jx3/limbus-translate/internal/align"
	"github.com/tool-jx3/limbus-translate/internal/fields"
	"github.com/tool-jx3/limbus-translate/internal/gold"
	"github.com/tool-jx3/limbus-translate/internal/jsonx"
	"github.com/tool-jx3/limbus-translate/internal/rubyx"
	"github.com/tool-jx3/limbus-translate/internal/rules"
	"github.com/tool-jx3/limbus-translate/internal/scope"
	"github.com/tool-jx3/limbus-translate/internal/store"
	"github.com/tool-jx3/limbus-translate/internal/suggest"
	"github.com/tool-jx3/limbus-translate/internal/units"
)

// FormatVersion is Meta.Format: the version of the layout and the JSON keys of
// the data. The viewer asks for a refresh when it meets another version.
const FormatVersion = 2

// searchLangs are the languages of the search corpus, in the order of
// Meta.Langs: search/<lang>.json holds one string per entry of search/keys.json.
var searchLangs = []string{"kr", "jp", "en", "zh"}

// search/id.json holds, for each entry of search/keys.json, the id of its
// dataList element (a string id as it is, a number id as written) on the first
// searched unit of the element, and "" on the others and outside dataList: an
// id search finds each element once. A number id is in no unit of the file.

// Meta is data/meta.json: where the data comes from and how much there is.
type Meta struct {
	// Format is FormatVersion; Export sets it.
	Format int `json:"format"`
	// RawTag is the snapshot of the KR, JP and EN texts.
	RawTag string `json:"raw_tag"`
	// RulesCommit is the rules commit the pack was built under.
	RulesCommit string `json:"rules_commit"`
	// TWCommit is the commit of the tw branch the TW texts are from.
	TWCommit string `json:"tw_commit"`
	// Release is the Release tag of TWCommit; "" when it has none.
	Release string `json:"release"`
	// Langs is the languages of the data; Export sets it.
	Langs []string `json:"langs"`
	// Files and Units are the number of files and of units; Export sets them.
	Files int `json:"files"`
	Units int `json:"units"`
	// Review counts the review items nobody confirmed; Export sets it.
	Review ReviewCounts `json:"review"`
}

// ReviewCounts is the number of unconfirmed items of each page of the review.
// Todo counts the lines of the to-do sections, Scope the scope proposals
// nobody declined.
type ReviewCounts struct {
	Suggestions int `json:"suggestions"`
	Warnings    int `json:"warnings"`
	Notes       int `json:"notes"`
	Todo        int `json:"todo"`
	Scope       int `json:"scope"`
}

// IndexFamily is a family of files in data/index.json: Files are the positions
// of its files in Index.Files.
type IndexFamily struct {
	ID    string `json:"id"`
	Files []int  `json:"files"`
	// Glossary is "hard" or "warn" (routing.yaml leaves "hard" out); Nodes are
	// the nodes the routing lists for the family, [] for the fallback.
	Glossary string   `json:"glossary"`
	Nodes    []string `json:"nodes"`
}

// Index is data/index.json. Files are in the order of OrderFiles, the order of
// the viewer's previous and next file, and the position of a file is its number
// in search/keys.json. Families are in the order of the files, the priority of
// the routing; a family without files is left out.
type Index struct {
	Families []IndexFamily `json:"families"`
	Files    []FileSummary `json:"files"`
	// Groups is the group tree of the sidebar, merged for display (see
	// buildGroups).
	Groups []IndexGroup `json:"groups"`
}

// Result is what Export wrote: Out is the directory, Files the number of files
// of the pack, Units the units in them, SearchUnits those in the search corpus
// and Bytes the size of everything written.
type Result struct {
	Out         string `json:"out"`
	Files       int    `json:"files"`
	Units       int    `json:"units"`
	SearchUnits int    `json:"search_units"`
	Bytes       int64  `json:"bytes"`
	// GlossaryBytes is the size of data/glossary/, part of Bytes.
	GlossaryBytes int64 `json:"glossary_bytes"`
	// PreviewBytes is the size of data/preview.json and data/preview/, part of
	// Bytes; 0 without Inputs.Preview.
	PreviewBytes int64 `json:"preview_bytes"`
	// Review is Meta.Review. ReviewMismatches are the groups of inconsistent
	// translations whose units do not add up to the evidence of the suggestion,
	// and NotesUnplaced the notes that sit on no unit.
	Review           ReviewCounts `json:"review"`
	ReviewMismatches []string     `json:"review_mismatches"`
	NotesUnplaced    int          `json:"notes_unplaced"`
}

// Export writes the data of the viewer to outDir: meta.json, index.json,
// files/<path> for each file of the KR pack, search/keys.json and
// search/{kr,jp,en,zh}.json, and review/{suggestions,warnings,notes,todo}.json
// and review/scope.json (Review.Scope), empty lists without in.Review, and
// glossary/index.json with glossary/<a>-<b>.json for each entry of the
// glossary (writeGlossary), names.json (the table of existing names, empty
// without in.Names), and with in.Preview preview.json and preview/<path> for
// each file (see PreviewFile). The corpus holds the units of every file in the
// order of the index, but not the copies (identifiers and texts that are the
// same in every language). meta supplies what Export cannot know: RawTag,
// RulesCommit, TWCommit and Release. The output depends on in alone, so the
// same inputs give the same bytes.
//
// outDir is emptied first: everything in it is removed, and Export does not
// check where it is, so the caller must. "." would be emptied. `lct site`
// refuses a directory outside the repo, the repo root, one that holds .git or
// tracked files, and the raw and tw worktrees.
func Export(in Inputs, meta Meta, outDir string) (Result, error) {
	if outDir == "" {
		return Result{}, errors.New("site: no output directory")
	}
	paths := OrderFiles(in.KR.Files(), in.Rules)
	// Everything that can be told without reading a file comes before the
	// directory is emptied.
	for _, p := range paths {
		if !filepath.IsLocal(filepath.FromSlash(p)) {
			return Result{}, fmt.Errorf("site: %q is not a path inside the pack", p)
		}
		if !in.ZH.Has(p) {
			return Result{}, fmt.Errorf("site: %s is not in the built pack; build the pack again", p)
		}
	}
	var rev Review
	if in.Review != nil {
		var err error
		if rev, err = BuildReview(in, paths); err != nil {
			return Result{}, err
		}
	}
	w := &writer{dir: outDir}
	if err := w.clear(); err != nil {
		return Result{}, err
	}

	idx := Index{Families: []IndexFamily{}, Files: make([]FileSummary, 0, len(paths))}
	var keys [][2]any
	corpus := make([][]string, len(searchLangs)) // by searchLangs
	var ids []string                             // search/id.json
	total := 0
	var previewBytes int64
	var guides *guideTable
	if in.Preview != nil {
		guides = &guideTable{texts: in.Preview.Guides, at: map[string]int{}}
	}
	goldUnits := map[string]GoldUnit{} // by key, the units of the sample found in the pack
	goldWanted := map[string]bool{}
	if in.Gold != nil {
		for _, g := range in.Gold.Units {
			goldWanted[g.Key] = true
		}
	}
	for n, p := range paths {
		// The copy units whose text KR, EN and JP share are searched: they are
		// what a player sees, such as a name the official packs keep as it is.
		// The other copies are identifiers and empty texts.
		searchedCopy := map[string]bool{} // by pointer
		file, sum, aligner, err := buildFile(in, p, func(u Unit, ku units.Unit, en, jp *align.LangAligned) {
			if u.O == store.OriginCopy && in.Fields != nil {
				// A unit translate_identical sends to be translated may still be a copy.
				if d := in.Fields.Classify(ku, en, jp); d.Translate || d.Reason == fields.ReasonIdenticalValue {
					searchedCopy[u.P] = true
				}
			}
		})
		if err != nil {
			return Result{}, err
		}
		for i := range file.Units {
			u := &file.Units[i]
			key := units.Key(p, u.P)
			if goldWanted[key] {
				gu := GoldUnit{Path: p, Ptr: u.P, KR: u.KR, JP: u.JP, EN: u.EN, ZH: in.Records[key].ZH}
				if !rubyx.Shipped(gu.ZH, u.ZH) {
					gu.Shipped = u.ZH
				}
				goldUnits[key] = gu
			}
			u.RV = rev.Refs[key]
			u.NT = rev.NoteText[key]
			if rev.Queued[key] {
				u.PQ = 1
			}
		}
		if err := w.writeJSON("files/"+p, file); err != nil {
			return Result{}, err
		}
		if in.Preview != nil {
			en, jp, err := aligner.Maps() // aligned by buildFile already
			if err != nil {
				return Result{}, fmt.Errorf("site: preview %s: %w", p, err)
			}
			pvs, err := in.Preview.Previewer.FileWith(p, en, jp)
			if err != nil {
				return Result{}, fmt.Errorf("site: preview %s: %w", p, err)
			}
			pf, err := buildPreviewFile(file, pvs, guides)
			if err != nil {
				return Result{}, err
			}
			before := w.bytes
			if err := w.writeJSON("preview/"+p, pf); err != nil {
				return Result{}, err
			}
			previewBytes += w.bytes - before
		}
		idx.Files = append(idx.Files, sum)
		if last := len(idx.Families) - 1; last >= 0 && idx.Families[last].ID == sum.Family {
			idx.Families[last].Files = append(idx.Families[last].Files, n)
		} else {
			idx.Families = append(idx.Families, indexFamily(in.Rules, sum.Family, n))
		}
		total += len(file.Units)
		elementIDs, err := entryIDs(in, p)
		if err != nil {
			return Result{}, err
		}
		idGiven := map[int]bool{} // by dataList index
		for _, u := range file.Units {
			if u.O == store.OriginCopy && !searchedCopy[u.P] {
				continue
			}
			id := ""
			if u.I >= 0 && u.I < len(elementIDs) && !idGiven[u.I] {
				id, idGiven[u.I] = elementIDs[u.I], true
			}
			ids = append(ids, id)
			keys = append(keys, [2]any{n, u.P})
			corpus[0] = append(corpus[0], u.KR)
			corpus[1] = append(corpus[1], deref(u.JP))
			corpus[2] = append(corpus[2], deref(u.EN))
			corpus[3] = append(corpus[3], u.ZH)
		}
	}

	if keys == nil {
		keys = [][2]any{}
	}
	if err := w.writeJSON("search/keys.json", keys); err != nil {
		return Result{}, err
	}
	for i, lang := range searchLangs {
		texts := corpus[i]
		if texts == nil {
			texts = []string{}
		}
		if err := w.writeJSON("search/"+lang+".json", texts); err != nil {
			return Result{}, err
		}
	}
	if ids == nil {
		ids = []string{}
	}
	if err := w.writeJSON("search/id.json", ids); err != nil {
		return Result{}, err
	}
	if err := w.writeJSON("names.json", buildNames(in.Names, in.Rules.Glossary, declinedOf(in.Review), rev.Suggestions)); err != nil {
		return Result{}, err
	}
	if err := w.writeJSON("gold.json", buildGold(in.Gold, goldUnits, in.Records)); err != nil {
		return Result{}, err
	}
	storyGroups(in, idx.Files)
	idx.Groups = buildGroups(idx.Files)
	if err := w.writeJSON("index.json", idx); err != nil {
		return Result{}, err
	}
	counts := countReview(rev)
	if rev.Suggestions == nil {
		rev.Suggestions, rev.Warnings, rev.Notes, rev.Todo = []SuggestionItem{}, []WarningItem{}, []NoteItem{}, []TodoSection{}
		rev.Scope = scope.Empty()
	}
	for _, f := range []struct {
		name string
		v    any
	}{
		{"suggestions", struct {
			Items []SuggestionItem `json:"items"`
		}{rev.Suggestions}},
		{"warnings", struct {
			Items []WarningItem `json:"items"`
		}{rev.Warnings}},
		{"notes", struct {
			Items []NoteItem `json:"items"`
		}{rev.Notes}},
		{"todo", struct {
			Sections []TodoSection `json:"sections"`
		}{rev.Todo}},
		{"scope", rev.Scope},
	} {
		if err := w.writeJSON("review/"+f.name+".json", f.v); err != nil {
			return Result{}, err
		}
	}
	before := w.bytes
	var accepted map[string]*Confirmed
	if in.Review != nil {
		accepted = confirmedIndex(in.Review.Accepted)
	}
	if err := writeGlossary(w, in.Rules, rev.Scope, accepted); err != nil {
		return Result{}, err
	}
	glossaryBytes := w.bytes - before
	if in.Preview != nil {
		shared := PreviewShared{RulesCommit: in.Preview.RulesCommit, Prompt: in.Preview.Prompt, Guides: guides.list}
		if shared.Guides == nil {
			shared.Guides = []PreviewGuide{}
		}
		before := w.bytes
		if err := w.writeJSON("preview.json", shared); err != nil {
			return Result{}, err
		}
		previewBytes += w.bytes - before
	}
	meta.Review = counts
	meta.Format = FormatVersion
	meta.Langs = append([]string(nil), searchLangs...)
	meta.Files, meta.Units = len(paths), total
	if err := w.writeJSON("meta.json", meta); err != nil {
		return Result{}, err
	}
	mismatches := rev.Mismatches
	if mismatches == nil {
		mismatches = []string{}
	}
	return Result{
		Out: outDir, Files: len(paths), Units: total, SearchUnits: len(keys), Bytes: w.bytes, GlossaryBytes: glossaryBytes, PreviewBytes: previewBytes,
		Review: counts, ReviewMismatches: mismatches, NotesUnplaced: rev.NotesUnplaced,
	}, nil
}

// GoldUnit is a unit of data/gold.json: the sample's unit with its texts. ZH
// is the translation of the record, the one lct gold set judges and lct gold
// report compares; Stale is that it is not the translation that was judged.
// Shipped is the string of the built pack where that is another text (a
// fallback, a stand-in, a field rule), and empty where it is the same.
type GoldUnit struct {
	Key     string  `json:"key"`
	Path    string  `json:"path"`
	Ptr     string  `json:"ptr"`
	Family  string  `json:"family"`
	Origin  string  `json:"origin"`
	KR      string  `json:"kr"`
	JP      *string `json:"jp,omitempty"`
	EN      *string `json:"en,omitempty"`
	ZH      string  `json:"zh"`
	Shipped string  `json:"shipped,omitempty"`
	Verdict string  `json:"verdict"`
	Note    string  `json:"note"`
	Stale   bool    `json:"stale"`
}

// Gold is data/gold.json. Without a sample it is {"units": []}. A unit of the
// sample that is not in the pack any more is left out of Units and counted in
// Missing (left out when 0); the report counts the whole sample.
type Gold struct {
	PerFamily int          `json:"per_family,omitempty"`
	Units     []GoldUnit   `json:"units"`
	Missing   int          `json:"missing,omitempty"`
	Report    *gold.Report `json:"report,omitempty"`
}

func buildGold(s *gold.Sample, found map[string]GoldUnit, records map[string]store.Record) Gold {
	g := Gold{Units: []GoldUnit{}}
	if s == nil || (s.Seed == 0 && len(s.Units) == 0) {
		return g
	}
	g.PerFamily = s.PerFamily
	current := map[string]string{}
	for _, su := range s.Units {
		current[su.Key] = records[su.Key].ZH
		u, ok := found[su.Key]
		if !ok {
			g.Missing++
			continue
		}
		u.Key, u.Family, u.Origin, u.Verdict, u.Note = su.Key, su.Family, su.Origin, su.Verdict, su.Note
		u.Stale = gold.Stale(su, u.ZH)
		g.Units = append(g.Units, u)
	}
	rep := gold.MakeReport(*s, current)
	rep.Missing = g.Missing
	g.Report = &rep
	return g
}

// countReview counts the items of r that nobody confirmed.
func countReview(r Review) ReviewCounts {
	var c ReviewCounts
	for _, s := range r.Suggestions {
		if s.Declined == nil {
			c.Suggestions++
		}
	}
	for _, w := range r.Warnings {
		if w.Accepted == nil {
			c.Warnings++
		}
	}
	for _, n := range r.Notes {
		if n.Declined == nil {
			c.Notes++
		}
	}
	for _, sec := range r.Todo {
		c.Todo += len(sec.Items)
	}
	for _, p := range r.Scope.Proposals {
		if p.Declined == nil {
			c.Scope++
		}
	}
	return c
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// writer writes the files of an export under dir and counts their bytes.
type writer struct {
	dir   string
	bytes int64
}

// clear empties the directory, which is made when it is not there.
func (w *writer) clear() error {
	entries, err := os.ReadDir(w.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return os.MkdirAll(w.dir, 0o755)
	}
	if err != nil {
		return fmt.Errorf("site: %w", err)
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(w.dir, e.Name())); err != nil {
			return fmt.Errorf("site: %w", err)
		}
	}
	return nil
}

// writeJSON writes v as JSON, compact and without escaping HTML characters, to
// rel, a slash-separated path under the directory. The data goes to a temporary
// file first, so that a file is either whole or not there.
func (w *writer) writeJSON(rel string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("site: encode %s: %w", rel, err)
	}
	full := filepath.Join(w.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Errorf("site: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(full), ".tmp-*")
	if err != nil {
		return fmt.Errorf("site: %w", err)
	}
	_, werr := tmp.Write(buf.Bytes())
	cerr := tmp.Close()
	if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), 0o644)); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("site: write %s: %w", rel, err)
	}
	if err := os.Rename(tmp.Name(), full); err != nil {
		os.Remove(tmp.Name())
		return fmt.Errorf("site: write %s: %w", rel, err)
	}
	w.bytes += int64(buf.Len())
	return nil
}

// indexFamily is the index entry of family id with its first file n: the
// routing's glossary mode and nodes.
func indexFamily(r *rules.Rules, id string, n int) IndexFamily {
	f := IndexFamily{ID: id, Files: []int{n}, Glossary: rules.GlossaryHard, Nodes: []string{}}
	for _, fr := range r.Routing.Families {
		if fr.ID == id {
			if fr.Glossary != "" {
				f.Glossary = fr.Glossary
			}
			f.Nodes = append(f.Nodes, fr.Nodes...)
			break
		}
	}
	return f
}

// declinedOf returns the declined entries of rv, none for a nil rv.
func declinedOf(rv *ReviewInputs) []suggest.Declined {
	if rv == nil {
		return nil
	}
	return rv.Declined
}

// entryIDs returns the id of each element of the dataList of path in the KR
// pack, by index: a string id as it is, a number id as written, and "" for an
// element with neither. A file with no dataList has none.
func entryIDs(in Inputs, path string) ([]string, error) {
	doc, err := in.KR.Doc(path)
	if err != nil {
		return nil, err
	}
	list, ok := doc.Get("/dataList")
	if !ok || list.Kind != jsonx.Array {
		return nil, nil
	}
	out := make([]string, len(list.Items))
	for i, item := range list.Items {
		if item.Kind != jsonx.Object {
			continue
		}
		id, ok := item.Get("/id")
		switch {
		case !ok:
		case id.Kind == jsonx.String:
			out[i] = id.Str
		case id.Kind == jsonx.Number:
			out[i] = id.Lit
		}
	}
	return out, nil
}
