package batch

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tool-jx3/limbus-translate/internal/existing"
	"github.com/tool-jx3/limbus-translate/internal/rules"
	"github.com/tool-jx3/limbus-translate/internal/store"
	"github.com/tool-jx3/limbus-translate/internal/units"
	"github.com/tool-jx3/limbus-translate/internal/validate"
)

// Codes of the issues Submit adds to those of validate.Check.
const (
	// CodeForeignName is a warning: the translation uses a name that only
	// the LTM translation uses.
	CodeForeignName = "foreign-name"
	// CodeLeaseLost: the unit is no longer pending, or it is not leased to
	// the batch (its lease was released or belongs to another batch now).
	CodeLeaseLost = "lease-lost"
	// CodeNotInBatch: the key is not one of the batch's units.
	CodeNotInBatch = "not-in-batch"
	// CodeDuplicateKey: the key was already answered in this submission.
	CodeDuplicateKey = "duplicate-key"
	// CodeKRMissing: the unit has left KR since the batch was cut.
	CodeKRMissing = "kr-missing"
	// CodeKRChanged: the KR text of the unit is not the one the batch was
	// cut with, so the translation answers an old text.
	CodeKRChanged = "kr-changed"
	// CodeNeedsReview: the unit ran out of attempts and waits for a person.
	CodeNeedsReview = "needs-review"
	// CodeTermDiffers: the translation uses the rendering of a term that a
	// unit of this submission registers, and that rendering differs from the
	// existing name or from most of the old translations of the KR word
	// (existing.OldTally). It is hard unless the note writes the KR word.
	CodeTermDiffers = "term-differs"
)

// ErrBadKey is returned by Submit when the batch or its out file holds a key
// that is not a unit key. Such a file is not the translator's answer to the
// batch; Submit has written nothing.
var ErrBadKey = errors.New("batch: invalid key")

// SubmitResult says what Submit did with the units it was given. The lists
// are never nil.
type SubmitResult struct {
	// Accepted are the keys whose translation was recorded.
	Accepted []string `json:"accepted"`
	// Reused are the keys of pending units that were not submitted and got
	// the translation of an accepted unit with the same text (twins).
	Reused []string `json:"reused"`
	// Rejected are the units that were not recorded, with the reasons.
	Rejected []Rejection `json:"rejected"`
	// ToFix are the keys of Rejected that the translator corrects and submits
	// again: rejected for their text, not for how they were submitted, and not
	// waiting for a person (NeedsReview).
	ToFix []string `json:"to_fix"`
	// Warnings are issues of accepted units.
	Warnings []Rejection `json:"warnings"`
	// NeedsReview are the rejected units that ran out of attempts and now
	// wait for a person: they stand in with their fallback text, or keep the
	// record they had when that is a translation of the current KR text.
	NeedsReview []string `json:"needs_review"`
	// Released are the units of the batch that were not submitted and were
	// still leased to it: their lease ended and they are free again.
	Released []string `json:"released"`
	// Notes is how many translator notes were added to .meta/notes.jsonl.
	// A note already stored with the same key, batch and text is not added
	// or counted again.
	Notes int `json:"notes"`
	// Terms is how many provisional terms were newly kept in
	// .meta/terms.jsonl.
	Terms int `json:"terms"`
	// TermsSkipped are the terms of accepted units that were not kept.
	TermsSkipped []SkippedTerm `json:"terms_skipped"`
	// TermsDiffer are the new terms that differ from the existing names or
	// the translations made before this update: they are stored but not in
	// force. Never nil.
	TermsDiffer []DifferingTerm `json:"terms_differ"`
}

// DifferingTerm is a provisional term that was stored but does not take
// effect, because it differs from the existing name or from most of the old
// translations of units that hold its KR. Examples are up to three of those
// old units.
type DifferingTerm struct {
	KR       string                `json:"kr"`
	ZH       string                `json:"zh"`
	Key      string                `json:"key"` // the unit that registered it
	Existing string                `json:"existing,omitempty"`
	OldUnits int                   `json:"old_units"`
	OldWith  int                   `json:"old_with"`
	Examples []existing.OldExample `json:"examples"`
}

// Rejection is a unit with the issues found in it. It is written as
// {key, errors} (spec 9.1); the warnings of accepted units have the same form.
type Rejection struct {
	Key    string           `json:"key"`
	Issues []validate.Issue `json:"errors"`
}

// protocolIssue is a hard issue about how a unit was submitted, not about its
// text.
func protocolIssue(code, format string, args ...any) validate.Issue {
	return validate.Issue{
		Code:     code,
		Severity: validate.SeverityHard,
		Class:    validate.ClassStructural,
		Message:  fmt.Sprintf(format, args...),
	}
}

// foreignNameIssues warns about each of names that zh contains, except the
// names on the ignore list and those that ours reports to be this
// translation's own. ours is asked only about a name zh contains.
func foreignNameIssues(zh string, names, ignore []string, ours func(name string) bool) []validate.Issue {
	var issues []validate.Issue
	for _, name := range names {
		if name != "" && strings.Contains(zh, name) && !slices.Contains(ignore, name) && !ours(name) {
			issues = append(issues, validate.Issue{
				Code:     CodeForeignName,
				Severity: validate.SeverityWarn,
				Class:    validate.ClassContent,
				Message:  fmt.Sprintf("the translation uses %q, a name only the LTM translation uses; use the name this translation gives the speaker", name),
			})
		}
	}
	return issues
}

// Submit takes the translations out for batch b.
//
// Only units of b are processed, each once; the others are rejected. A unit
// is processed while it is still pending, it is not flagged needs_review, it
// is leased to b (the lease may have run out, but no other batch may hold
// it), and its KR text is the one b was cut with. Its text is
// normalized (validate.Normalize, then the space after the keyword names of
// env.KeywordNames) and checked as a new translation in the file of its key,
// whichever of the files of b that is. Without a hard issue it
// becomes a record (origin claude) and leaves the queue. With one, its attempts grow
// and it keeps its lease, so the owner of b can send the fix; at maxAttempts
// the lease ends and the unit gets a fallback record (the EN text, else KR)
// flagged needs_review and stays in the queue flagged. A record that is a
// translation of the KR text there is now (see keepsRecord) is not replaced by
// the fallback: its text stays as it is, and the record and the queue item are
// flagged needs_review.
//
// A unit that is accepted passes its translation on to its twins, the pending
// units of the same text (see reuseForTwins); they are listed in Reused.
//
// A unit that b already got accepted is accepted again without being written
// again, so the whole out file can be sent once more. Units of b that are not
// in out lose b's lease. A unit that left KR, or whose KR changed, is
// rejected without counting an attempt and loses b's lease.
//
// The note of every unit of b in out, accepted or not, is kept in
// .meta/notes.jsonl with the batch, the sha of the KR text b was cut with and
// the model (see store.AppendNotes); notes on keys outside b are dropped.
//
// Every key of the batch and of out must be a unit key (ErrBadKey), checked
// before anything is written.
//
// Everything happens in one store lock. maxAttempts 0 means DefaultMaxAttempts.
func Submit(env Env, b *Batch, out []OutUnit, model string, maxAttempts int) (*SubmitResult, error) {
	if err := env.check(); err != nil {
		return nil, err
	}
	if b == nil || b.ID == "" {
		return nil, errors.New("batch: no batch to submit")
	}
	if maxAttempts < 0 {
		return nil, errors.New("batch: maxAttempts must not be negative")
	}
	if maxAttempts == 0 {
		maxAttempts = DefaultMaxAttempts
	}

	// Every key is checked before anything is written, notes included: a file
	// with a key that is no key is refused whole.
	if err := checkKeys(b, out); err != nil {
		return nil, err
	}

	res := &SubmitResult{
		Accepted: []string{}, Reused: []string{}, Rejected: []Rejection{}, ToFix: []string{}, Warnings: []Rejection{}, NeedsReview: []string{}, Released: []string{}, TermsSkipped: []SkippedTerm{}, TermsDiffer: []DifferingTerm{},
	}
	err := env.Store.WithLock(func() error {
		records, err := env.Store.LoadRecords()
		if err != nil {
			return err
		}
		pending, err := env.Store.LoadPending()
		if err != nil {
			return err
		}
		s := &submission{
			env: env, batch: b, model: model, maxAttempts: maxAttempts,
			records: records, pending: pending, res: res,
			index:   make(map[string]int, len(pending)),
			batchKR: make(map[string]string, len(b.Units)),
			seen:    map[string]bool{},
			removed: map[int]bool{},
			ld:      newLoader(env),
		}
		for i, it := range pending {
			s.index[it.Key] = i
		}
		for _, u := range b.Units {
			s.batchKR[u.Key] = u.KR
		}
		if err := s.findDifferingTerms(out); err != nil {
			return err
		}
		for _, o := range out {
			if err := s.unit(o); err != nil {
				return err
			}
		}
		if err := s.reuseForTwins(); err != nil {
			return err
		}
		s.releaseOmitted()

		// Notes and terms first: storing one twice is harmless, and a failure
		// here leaves the rest unchanged.
		if res.Notes, err = env.Store.AppendNotes(s.notes); err != nil {
			return err
		}
		if res.Terms, err = s.keepTerms(); err != nil {
			return err
		}
		kept := make([]store.PendingItem, 0, len(pending))
		for i, it := range pending {
			if !s.removed[i] {
				kept = append(kept, it)
			}
		}
		// Records first: a crash in between leaves accepted units pending,
		// which costs a second translation, instead of losing them.
		if err := env.Store.SaveRecords(records); err != nil {
			return err
		}
		return env.Store.SavePending(kept)
	})
	if err != nil {
		return nil, err
	}
	res.ToFix = toFix(res)
	return res, nil
}

// protocolCodes are the codes of the issues protocolIssue makes: a unit
// rejected with one of them cannot be fixed by changing its translation.
var protocolCodes = map[string]bool{
	CodeLeaseLost: true, CodeNotInBatch: true, CodeDuplicateKey: true,
	CodeKRMissing: true, CodeKRChanged: true, CodeNeedsReview: true,
}

// toFix is SubmitResult.ToFix of res, in the order of res.Rejected.
func toFix(res *SubmitResult) []string {
	waiting := map[string]bool{}
	for _, k := range res.NeedsReview {
		waiting[k] = true
	}
	keys := []string{}
	for _, r := range res.Rejected {
		if waiting[r.Key] || slices.ContainsFunc(r.Issues, func(i validate.Issue) bool { return protocolCodes[i.Code] }) {
			continue
		}
		keys = append(keys, r.Key)
	}
	return keys
}

// checkKeys returns an ErrBadKey error for the first key of the batch or of
// its out file that is not a unit key.
func checkKeys(b *Batch, out []OutUnit) error {
	for _, u := range b.Units {
		if _, _, err := units.SplitKey(u.Key); err != nil {
			return fmt.Errorf("%w in batch %s: %w", ErrBadKey, b.ID, err)
		}
	}
	for _, o := range out {
		if _, _, err := units.SplitKey(o.Key); err != nil {
			return fmt.Errorf("%w in the out file of batch %s: %w", ErrBadKey, b.ID, err)
		}
	}
	return nil
}

// submission is the state of one Submit call.
type submission struct {
	env         Env
	batch       *Batch
	model       string
	maxAttempts int

	records map[string]store.Record
	pending []store.PendingItem
	res     *SubmitResult

	index   map[string]int    // key -> index in pending
	batchKR map[string]string // keys of the batch's units -> the KR text they were cut with
	seen    map[string]bool   // keys of the batch's units already answered
	removed map[int]bool      // pending indexes to drop
	ld      *loader
	notes   []store.Note // the notes of the batch's units, in out order

	accepted []acceptedUnit // the units accepted, in out order
	terms    []termCandidate

	// stored are the renderings of the provisional terms stored before this
	// submission, by KR; tally counts the old units of the terms the out file
	// registers for the first time (nil when there is none); differing are
	// those of them that differ from the old translations.
	stored    map[string][]string
	tally     *existing.OldTally
	differing []differingTerm
}

// differingTerm is a term the out file registers for the first time whose
// rendering differs from the existing name or from the old translations.
type differingTerm struct {
	term     rules.Term // KR and ZH, matched as a word
	use      store.OldUse
	examples []existing.OldExample
}

// termCandidate is a term of an accepted unit that passed the checks.
type termCandidate struct {
	key string
	NewTerm
}

// collectTerms checks the terms a unit registers against its KR text and its
// normalized translation. Those that fit wait in s.terms; the others are
// listed in the result.
func (s *submission) collectTerms(key, kr, zh string, terms []NewTerm) {
	for _, t := range terms {
		reason := ""
		switch {
		case strings.TrimSpace(t.KR) == "":
			reason = "kr is empty"
		case utf8.RuneCountInString(t.KR) < 2:
			reason = "kr is shorter than two characters"
		case !strings.Contains(kr, t.KR):
			reason = "kr is not in the KR text of the unit"
		case t.ZH == "" || !strings.Contains(zh, t.ZH):
			reason = "zh is not in the translation"
		}
		if reason != "" {
			s.res.TermsSkipped = append(s.res.TermsSkipped, SkippedTerm{Key: key, KR: t.KR, ZH: t.ZH, Reason: reason})
			continue
		}
		s.terms = append(s.terms, termCandidate{key: key, NewTerm: t})
	}
}

// keepTerms stores the terms collected as provisional terms. The first
// rendering of a KR word stands; another rendering of it is stored flagged as
// a conflict; one already stored is not stored again. A KR with a glossary
// entry is stored as it is, without a comparison. A first rendering that
// differs from the existing name or from the old translations (see
// existing.OldTally) is stored with Old, so that it is not in force, and
// listed in the result.
func (s *submission) keepTerms() (int, error) {
	if len(s.terms) == 0 {
		return 0, nil
	}
	renderings := map[string][]string{}
	for kr, zh := range s.stored {
		renderings[kr] = slices.Clone(zh)
	}
	inGlossary := s.glossaryKRs()
	var fresh []termCandidate
	seenNew := map[[2]string]bool{}
	for _, c := range s.terms {
		id := [2]string{c.KR, c.ZH}
		if len(renderings[c.KR]) == 0 && !inGlossary[c.KR] && !seenNew[id] {
			seenNew[id] = true
			fresh = append(fresh, c)
		}
	}
	// The fresh terms of the accepted units are among those the out file
	// registers, which findDifferingTerms tallied already.
	tally := s.tally
	if tally == nil && len(fresh) > 0 {
		var err error
		if tally, err = s.tallyOld(fresh); err != nil {
			return 0, err
		}
	}
	now := s.env.now().UTC().Format(time.RFC3339)
	var add []store.ProvisionalTerm
	for _, c := range s.terms {
		have := renderings[c.KR]
		if slices.Contains(have, c.ZH) {
			continue
		}
		renderings[c.KR] = append(have, c.ZH)
		p := store.ProvisionalTerm{
			KR: c.KR, ZH: c.ZH, Key: c.key, Batch: s.batch.ID, RawTag: s.env.RawTag, Time: now, Conflict: len(have) > 0,
		}
		if len(have) == 0 && !inGlossary[c.KR] {
			use, examples, differs := tally.Use(s.env.Names, c.KR, c.ZH)
			if differs {
				p.Old = &use
				s.res.TermsDiffer = append(s.res.TermsDiffer, DifferingTerm{
					KR: c.KR, ZH: c.ZH, Key: c.key, Existing: use.Existing,
					OldUnits: use.Units, OldWith: use.With, Examples: nonNilExamples(examples),
				})
			}
		}
		add = append(add, p)
	}
	return s.env.Store.AppendTerms(add)
}

// glossaryKRs are the KR words of the glossary entries, in any status: a term
// with one of them is not compared with the old translations.
func (s *submission) glossaryKRs() map[string]bool {
	in := map[string]bool{}
	for _, g := range s.env.Rules.Glossary {
		in[g.KR] = true
	}
	return in
}

// findDifferingTerms loads the provisional terms stored so far and finds the
// terms the out file registers for the first time (no rendering of their KR is
// stored, and the glossary has no entry for it) that differ from the existing
// name or from the old translations (existing.OldTally.Use). A unit that uses
// one of them is rejected (see differIssues), so that the translator writes
// the old rendering before anything is stored. The old units are scanned once,
// and not at all when the out file registers no such term.
func (s *submission) findDifferingTerms(out []OutUnit) error {
	stored, err := s.env.Store.LoadTerms()
	if err != nil {
		return err
	}
	s.stored = map[string][]string{}
	for _, t := range stored {
		s.stored[t.KR] = append(s.stored[t.KR], t.ZH)
	}
	inGlossary := s.glossaryKRs()
	var cands []termCandidate
	seen := map[[2]string]bool{}
	for _, o := range out {
		kr, ok := s.batchKR[o.Key]
		if !ok {
			continue
		}
		for _, t := range o.Terms {
			id := [2]string{t.KR, t.ZH}
			if strings.TrimSpace(t.KR) == "" || utf8.RuneCountInString(t.KR) < 2 || t.ZH == "" || !strings.Contains(kr, t.KR) ||
				len(s.stored[t.KR]) > 0 || inGlossary[t.KR] || seen[id] {
				continue
			}
			seen[id] = true
			cands = append(cands, termCandidate{key: o.Key, NewTerm: t})
		}
	}
	if len(cands) == 0 {
		return nil
	}
	if s.tally, err = s.tallyOld(cands); err != nil {
		return err
	}
	for _, c := range cands {
		if use, examples, differs := s.tally.Use(s.env.Names, c.KR, c.ZH); differs {
			s.differing = append(s.differing, differingTerm{
				term: rules.Term{KR: c.KR, ZH: c.ZH, Match: rules.MatchWord}, use: use, examples: examples,
			})
		}
	}
	return nil
}

// maxExampleRunes is how much of an old translation a term-differs message
// quotes.
const maxExampleRunes = 60

// differIssues returns a hard term-differs issue for each differing term the
// unit uses: its KR text holds the KR word and its translation the rendering,
// and its note does not write the KR word (as the term matches a KR text).
func (s *submission) differIssues(kr, zh, note string) []validate.Issue {
	if len(s.differing) == 0 {
		return nil
	}
	plainKR, plainZH := validate.MatchText(kr), validate.MatchText(zh)
	var issues []validate.Issue
	for _, d := range s.differing {
		if !d.term.OccursIn(plainKR) || !strings.Contains(plainZH, d.term.ZH) || d.term.OccursIn(note) {
			continue
		}
		var old strings.Builder
		if d.use.Existing != "" {
			fmt.Fprintf(&old, "the existing name is %q", d.use.Existing)
		} else {
			fmt.Fprintf(&old, "%d of the %d old units that hold it write %q", d.use.With, d.use.Units, d.term.ZH)
		}
		var quoted []string
		for _, ex := range d.examples {
			if q := strconv.Quote(clip(ex.ZH, maxExampleRunes)); !slices.Contains(quoted, q) {
				quoted = append(quoted, q)
			}
		}
		if len(quoted) > 0 {
			old.WriteString("; old translations: " + strings.Join(quoted, " / "))
		}
		issues = append(issues, validate.Issue{
			Code:     CodeTermDiffers,
			Severity: validate.SeverityHard,
			Class:    validate.ClassContent,
			Message: fmt.Sprintf("%q is rendered %q here, but the translations made before this update do not say so (%s): use their rendering when it is the same thing, or write the KR word and the reason in the note",
				d.term.KR, d.term.ZH, old.String()),
			Term:   d.term.KR,
			TermZH: d.term.ZH,
		})
	}
	return issues
}

// clip returns s cut to at most n runes, with "…" when it was cut.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// tallyOld counts the old units of the KR source that hold the KR of the
// candidates: those with a record whose translation was made from this KR
// text before the update of the raw tag.
func (s *submission) tallyOld(cands []termCandidate) (*existing.OldTally, error) {
	terms := make([]rules.Term, len(cands))
	for i, c := range cands {
		terms[i] = rules.Term{KR: c.KR, ZH: c.ZH}
	}
	tally := existing.NewOldTally(terms)
	for _, file := range s.env.Src.KR.Files() {
		doc, err := s.env.Src.KR.Doc(file)
		if err != nil {
			return nil, err
		}
		for _, u := range units.Extract(file, doc) {
			key := units.Key(u.File, u.Pointer)
			rec, ok := s.records[key]
			if ok && rec.KRSha == units.KRSha(u.KR) && existing.IsOld(rec, s.env.RawTag) {
				tally.Add(key, u.KR, rec.ZH)
			}
		}
	}
	return tally, nil
}

func nonNilExamples(e []existing.OldExample) []existing.OldExample {
	if e == nil {
		return []existing.OldExample{}
	}
	return e
}

func (s *submission) reject(key string, issues ...validate.Issue) {
	s.res.Rejected = append(s.res.Rejected, Rejection{Key: key, Issues: issues})
}

// owns reports whether pending item i is leased to the batch, whether or not
// the lease has run out. A unit without a lease was never handed to the batch,
// or has been released; the batch file cannot make it the batch's.
func (s *submission) owns(i int) bool {
	l := s.pending[i].Lease
	return l != nil && l.Batch == s.batch.ID
}

// release ends the lease of pending item i if it is the batch's.
func (s *submission) release(i int) bool {
	if l := s.pending[i].Lease; l != nil && l.Batch == s.batch.ID {
		s.pending[i].Lease = nil
		return true
	}
	return false
}

// unit handles one translation.
func (s *submission) unit(o OutUnit) error {
	batchKR, inBatch := s.batchKR[o.Key]
	if !inBatch {
		s.reject(o.Key, protocolIssue(CodeNotInBatch, "%s is not a unit of batch %s", o.Key, s.batch.ID))
		return nil
	}
	if o.Note != "" {
		s.notes = append(s.notes, store.Note{
			Key: o.Key, Batch: s.batch.ID, KRSha: units.KRSha(batchKR), Model: s.model, Note: o.Note,
		})
	}
	if s.seen[o.Key] {
		s.reject(o.Key, protocolIssue(CodeDuplicateKey, "%s was submitted more than once; only the first is used", o.Key))
		return nil
	}
	s.seen[o.Key] = true

	i, pending := s.index[o.Key]
	if !pending {
		// Sending the whole out file again must not fail on what was
		// accepted the first time.
		if rec, ok := s.records[o.Key]; ok && rec.Origin == store.OriginClaude && rec.Batch == s.batch.ID {
			s.res.Accepted = append(s.res.Accepted, o.Key)
			return nil
		}
		s.reject(o.Key, protocolIssue(CodeLeaseLost, "%s is no longer pending; it was translated or requeued since batch %s was cut", o.Key, s.batch.ID))
		return nil
	}
	item := &s.pending[i]
	// Before the lease: a unit that waits for a person has none.
	if hasFlag(item.Flags, store.FlagNeedsReview) {
		s.reject(o.Key, protocolIssue(CodeNeedsReview, "%s ran out of attempts and waits for a person; it takes no more translations", o.Key))
		return nil
	}
	if !s.owns(i) {
		if item.Lease == nil {
			s.reject(o.Key, protocolIssue(CodeLeaseLost, "%s is not leased to batch %s: its lease was released, or the batch never held it", o.Key, s.batch.ID))
		} else {
			s.reject(o.Key, protocolIssue(CodeLeaseLost, "%s is leased to another batch now, not to %s", o.Key, s.batch.ID))
		}
		return nil
	}

	file, pointer, err := units.SplitKey(o.Key)
	if err != nil {
		return err // the pending queue only holds valid keys
	}
	fd, err := s.ld.file(file)
	if err != nil {
		return err
	}
	pos, inKR := 0, false
	if fd != nil {
		pos, inKR = fd.index[pointer]
	}
	if !inKR {
		s.release(i)
		s.reject(o.Key, protocolIssue(CodeKRMissing, "%s is no longer in the KR text", o.Key))
		return nil
	}
	kr := fd.units[pos].KR
	if kr != batchKR {
		s.release(i)
		s.reject(o.Key, protocolIssue(CodeKRChanged, "the KR text of %s changed since batch %s was cut; the unit will be handed out again with the new text", o.Key, s.batch.ID))
		return nil
	}

	var jp, en string
	if a, err := fd.aligned(langJP, pointer); err != nil {
		return err
	} else if a != nil {
		jp = a.Value
	}
	if a, err := fd.aligned(langEN, pointer); err != nil {
		return err
	} else if a != nil {
		en = a.Value
	}
	v := Judge(s.env, s.provisional(), file, pointer, kr, o.ZH, o.Note, jp, en)
	if !v.Rejected {
		if is := s.differIssues(kr, v.ZH, o.Note); len(is) > 0 {
			v = Verdict{ZH: v.ZH, Issues: append(v.Issues, is...), Rejected: true}
		}
	}
	zh, issues := v.ZH, v.Issues
	existing, hasRecord := s.records[o.Key]
	since := s.since(o.Key)

	if v.Rejected {
		s.reject(o.Key, issues...)
		item.Attempts++
		item.LastError = hardIssues(issues)
		if item.Attempts < s.maxAttempts {
			return nil // the lease stays, for the fix
		}
		item.Lease = nil
		item.Flags = withFlag(item.Flags, store.FlagNeedsReview)
		s.res.NeedsReview = append(s.res.NeedsReview, o.Key)
		if hasRecord && keepsRecord(existing, kr) {
			// The record stays, but the unit is stuck: flag it, so that the
			// build reports it for a person to look at.
			existing.Flags = withFlag(existing.Flags, store.FlagNeedsReview)
			s.records[o.Key] = existing
			return nil
		}
		text, err := fallbackText(fd, pointer, kr)
		if err != nil {
			return err
		}
		s.records[o.Key] = store.Record{
			Key:    o.Key,
			KRSha:  units.KRSha(kr),
			ZH:     text,
			Origin: store.OriginFallback,
			Since:  since,
			Rules:  s.env.RulesCommit,
			Flags:  withFlag(existing.Flags, store.FlagNeedsReview),
		}
		return nil
	}

	s.records[o.Key] = s.claudeRecord(o.Key, kr, zh)
	s.removed[i] = true
	s.res.Accepted = append(s.res.Accepted, o.Key)
	s.collectTerms(o.Key, kr, zh, o.Terms)
	s.accepted = append(s.accepted, acceptedUnit{key: o.Key, file: file, group: TextGroupOf(s.env.Rules, fd.doc, fd.units[pos]), zh: zh, note: o.Note})
	if len(issues) > 0 {
		s.res.Warnings = append(s.res.Warnings, Rejection{Key: o.Key, Issues: issues})
	}
	return nil
}

// hardEntry reports whether the entry behind the term-missing issue is
// check: hard. No entry behind the issue is a broken invariant, and it only
// warns.
func hardEntry(entries []rules.Term, is validate.Issue) bool {
	for _, t := range entries {
		if t.KR == is.Term && t.ZH == is.TermZH && t.Hard() {
			return true
		}
	}
	return false
}

// noteNames reports whether note writes the KR term of the entry behind the
// term-missing issue, as the entry matches a KR text (an entry that matches as a word
// needs the term as a word).
func noteNames(entries []rules.Term, is validate.Issue, note string) bool {
	for _, t := range entries {
		if t.KR == is.Term && t.ZH == is.TermZH && t.OccursIn(note) {
			return true
		}
	}
	// No entry behind the issue is a broken invariant: the issue stays hard.
	return false
}

// provisional returns the provisional terms Submit holds the translations to:
// those the batch carried in its glossary (provisional: true) that are still
// in force. A term registered after the batch was cut is not asked of it, and
// one declined or taken into the glossary since is no longer asked at all.
// The batch glossary only decides which KRs are checked; the rendering is the
// one in env.Provisional now, the one the next batch would carry.
//
// A term declined between cut and submit no longer covers a glossary term
// either (TermsIn), so a glossary term it covered in a unit becomes required
// there at submission. This is the same edge as an edit of the glossary
// between cut and submit: the rules in force at submission decide.
func (s *submission) provisional() []rules.Term {
	return provisionalOf(s.batch.Glossary, s.env.Provisional)
}

// hardIssues is the text PendingItem.LastError holds for issues: the code and
// the message of each hard issue, on one line.
func hardIssues(issues []validate.Issue) string {
	var parts []string
	for _, is := range issues {
		if is.Severity == validate.SeverityHard {
			parts = append(parts, is.Code+": "+strings.Join(strings.Fields(is.Message), " "))
		}
	}
	return strings.Join(parts, "; ")
}

// since is the raw tag a record written for key now starts at: that of the
// record it replaces, else that of the snapshot.
func (s *submission) since(key string) string {
	if rec, ok := s.records[key]; ok && rec.Since != "" {
		return rec.Since
	}
	return s.env.RawTag
}

// claudeRecord is the record of a translation accepted for key, a unit whose
// KR text is kr: the record of a new translation under the rules of now,
// made by the submitter's model in this batch.
func (s *submission) claudeRecord(key, kr, zh string) store.Record {
	prevKR, prevZH := s.previous(key)
	return store.Record{
		PrevKR:  prevKR,
		PrevZH:  prevZH,
		Key:     key,
		KRSha:   units.KRSha(kr),
		ZH:      zh,
		Origin:  store.OriginClaude,
		Since:   s.since(key),
		Written: s.env.RawTag,
		Rules:   s.env.RulesCommit,
		Model:   s.model,
		Batch:   s.batch.ID,
		Flags:   withoutFlag(s.records[key].Flags, store.FlagNeedsReview),
	}
}

// previous returns the KR text and the translation the batch showed for the
// unit key as its previous version, when the unit is translated again because
// its KR changed and the batch has both; else two empty strings.
func (s *submission) previous(key string) (prevKR, prevZH string) {
	for i := range s.batch.Units {
		u := &s.batch.Units[i]
		if u.Key != key {
			continue
		}
		if u.Reason == ReasonKRChanged && u.PrevKR != "" && u.PrevZH != "" {
			return u.PrevKR, u.PrevZH
		}
		break
	}
	return "", ""
}

// keepsRecord reports whether a unit that ran out of attempts keeps the record
// it had: the record was made from the KR text there is now and is a
// translation of it, not itself a stand-in. A requeued unit that cannot be
// translated again then keeps the translation a person wanted improved, which
// is better than the EN text. Any other record (made from another KR text, or
// a fallback) is replaced by a fresh stand-in.
func keepsRecord(rec store.Record, kr string) bool {
	return rec.KRSha == units.KRSha(kr) && rec.Origin != store.OriginFallback
}

// fallbackText is the text that stands in for a translation that failed: the
// EN text aligned to the unit, or KR when there is none.
func fallbackText(fd *fileData, pointer, kr string) (string, error) {
	en, err := fd.aligned(langEN, pointer)
	if err != nil {
		return "", err
	}
	if en != nil && strings.TrimSpace(en.Value) != "" {
		return en.Value, nil
	}
	return kr, nil
}

// releaseOmitted ends the lease of the batch's units that were not answered
// and reports them in Released. A lease that has passed to another batch is
// not ours to end.
func (s *submission) releaseOmitted() {
	for _, u := range s.batch.Units {
		if s.seen[u.Key] {
			continue
		}
		if i, ok := s.index[u.Key]; ok && s.release(i) {
			s.res.Released = append(s.res.Released, u.Key)
		}
	}
}
