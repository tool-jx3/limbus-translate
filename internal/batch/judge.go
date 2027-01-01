package batch

import (
	"slices"
	"strings"

	"github.com/tool-jx3/limbus-translate/internal/rules"
	"github.com/tool-jx3/limbus-translate/internal/units"
	"github.com/tool-jx3/limbus-translate/internal/validate"
)

// Verdict is how a translation fares under the submit check.
type Verdict struct {
	// ZH is the translation after normalization; it is the text that is
	// checked and, if accepted, recorded.
	ZH string
	// Issues are the findings. A rejected verdict holds those of the check;
	// an accepted one adds the foreign-name warnings.
	Issues []validate.Issue
	// Rejected is true when an issue is hard.
	Rejected bool
}

// Judge decides whether the translation zh of the KR text kr of the unit at
// pointer in file passes the submit check, the one decision Submit and the
// preview share so that they cannot drift apart. prov are the provisional
// terms the translation is held to (see provisionalOf); note is the
// translator's note of the unit.
//
// The text is normalized (validate.Normalize, then, in a field where the game
// links status names (validate.KeywordField), the space after the keyword names
// of env.KeywordNames) and checked as a new translation. A missing
// glossary rendering is only a warning in CheckNew; here it is hard where the
// entry behind it is check: hard (a provisional term never is), unless the
// note names the term, the way the entry itself matches a KR text. A family
// with glossary: warn keeps it a warning whatever the note says. An entry of
// check: off has no term-missing to begin with (rules.Term.ToValidate), so
// nothing of it is escalated; its forbidden renderings are hard as any.
//
// A name field whose translation differs from the existing name its JP or EN
// text points at (existing.Index.DiffersAt: the note does not write the KR
// name) is hard too: the same name must not get a second spelling unless the
// translator says why. jp and en are the texts aligned to the unit ("" when
// none). The build and the site keep name-differs a warning, as they judge
// translations that are already there.
//
// A number of a game mechanic that does not match KR (number-mismatch,
// threshold-mismatch) is a warning in the check and hard here, unless the note
// writes the KR numbers in question: the check cannot read every wording, so a
// translator who looked again may keep the text by saying why.
//
// Foreign names are warned about only when the translation is accepted, so a
// rejected verdict never carries them. A foreign name that this translation
// itself gives a name of kr, by an entry or by the main rendering of the
// existing name, is not foreign there: the list dates from the bootstrap, and
// the names have moved on since.
func Judge(env Env, prov []rules.Term, file, pointer, kr, zh, note, jp, en string) Verdict {
	zh = validate.Normalize(kr, zh)
	if validate.KeywordField(file, pointer) {
		zh = validate.NormalizeKeywordSpace(zh, env.KeywordNames)
	}
	hits := env.Rules.GlossaryHits(file, kr) // looked up once for the check and the entries
	var scriptOK []string
	if env.Scripts != nil {
		scriptOK = env.Scripts.For(file)
	} else {
		scriptOK = env.Rules.ScriptRenderings(file)
	}
	issues := checkNewTerms(hits, prov, file, pointer, kr, zh, scriptOK, env.Rules.RubyCustomizeAt(file, pointer, kr))
	entries := append(slices.Clip(hits), prov...)
	warnOnly := env.Rules.GlossaryWarnOnly(file)
	for j := range issues {
		if issues[j].Code == validate.CodeTermMissing && !warnOnly && hardEntry(entries, issues[j]) && !noteNames(entries, issues[j], note) {
			issues[j].Severity = validate.SeverityHard
		}
	}
	for j := range issues {
		if len(issues[j].Numbers) > 0 && !validate.HasNumbers(note, issues[j].Numbers) {
			issues[j].Severity = validate.SeverityHard
		}
	}
	if env.Names != nil {
		if is := env.Names.DiffersAt(file, units.FieldName(pointer), kr, zh, note, jp, en); is != nil {
			is.Severity = validate.SeverityHard
			issues = append(issues, *is)
		}
	}
	if validate.HasHard(issues) {
		return Verdict{ZH: zh, Issues: issues, Rejected: true}
	}
	ours := func(name string) bool {
		return slices.ContainsFunc(entries, func(t rules.Term) bool {
			return strings.Contains(t.ZH, name) || slices.ContainsFunc(t.Also, func(a string) bool { return strings.Contains(a, name) })
		}) || env.Names.Gives(kr, name)
	}
	issues = append(issues, foreignNameIssues(zh, env.ForeignNames, env.Rules.ForeignIgnore, ours)...)
	return Verdict{ZH: zh, Issues: issues}
}

// provisionalOf returns the provisional terms of inForce that the glossary of
// a batch carries (provisional: true). The batch glossary only decides which
// KRs are checked; the rendering is the one in inForce, the one the next
// batch would carry.
func provisionalOf(glossary []rules.Term, inForce []rules.Term) []rules.Term {
	var out []rules.Term
	for _, g := range glossary {
		if !g.Provisional {
			continue
		}
		for _, t := range inForce {
			if t.KR == g.KR {
				out = append(out, t)
				break
			}
		}
	}
	return out
}
