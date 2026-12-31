package validate

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The number checks compare the numbers of a game mechanic (what a skill, a
// passive, a status, a keyword, an E.G.O gift or a panic does) with those of
// KR. They are heuristics over how both languages word a number, so they only
// warn; the submit check rejects a new translation for them unless the note
// writes the numbers (batch.Judge). The idea is that of the translation
// checks of LCTA_ToolboxNeo (github.com/HZBHZB1234/LCTA_ToolboxNeo).

// mechanicFamilies are the families whose descriptions state game mechanics,
// and mechanicFields the fields that do (the last step of a pointer).
var (
	mechanicFamilies = []string{"Skills", "Passive", "Passives", "Bufs", "BattleKeywords", "EGOgift", "PanicInfo"}
	mechanicFields   = []string{"desc", "summary", "simpleDesc", "lowMoraleDescription", "panicDescription"}
)

// isMechanic reports whether the unit of ctx states a game mechanic.
func isMechanic(ctx Context) bool {
	if ctx.Pointer == "" || !slices.Contains(mechanicFamilies, family(ctx.File)) {
		return false
	}
	field := fieldPath(ctx.Pointer)
	return slices.Contains(mechanicFields, field[strings.LastIndexByte(field, '/')+1:])
}

var (
	numRe      = regexp.MustCompile(`\d+(?:\.\d+)?`)
	thousandRe = regexp.MustCompile(`(\d),(\d{3})\b`)
	// mixedNumRe matches a number that a placeholder is a part of ({0}0%):
	// the two languages may split it differently.
	mixedNumRe = regexp.MustCompile(`\}\d|\d\{\d+\}`)
	// timesRe matches a multiple (2배), which a translation may give as +100%.
	timesRe = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*배`)
	capRe   = regexp.MustCompile(`최대\s*\+?(\d+(?:\.\d+)?)`)
	boundRe = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*%?\s*(?:개|회|명|인|단계|스택|칸|턴|층|번|종|점)?\s*(?:인 |을 |를 )?(이상|이하|미만|초과)`)
	perKRRe = regexp.MustCompile(`(?:턴|전투)\s*당[^)\n]{0,12}?(\d+)\s*회`)
	perZHRe = regexp.MustCompile(`每(?:1|一)?[個回]?(?:回合|場|次戰鬥|輪|關卡|遭遇戰)|整場|僅限本回合`)
)

// zhNumerals are the Chinese numerals of the small numbers that a translation
// may put in words (2명 is 兩名).
var zhNumerals = map[string]string{
	"1": "一首", "2": "二兩雙", "3": "三", "4": "四", "5": "五", "6": "六", "7": "七", "8": "八", "9": "九", "10": "十",
}

// mechanicText returns the text of s that the number checks read: without its
// tags, with a mark for each [ID] and placeholder so that the digits around
// one stay apart, and with 1,000 written 1000.
func mechanicText(s string) string {
	s = tagRe.ReplaceAllString(s, "")
	s = idRe.ReplaceAllString(s, "〓")
	s = placeholderRe.ReplaceAllString(s, "〓")
	return thousandRe.ReplaceAllString(s, "$1$2")
}

// checkNumbers runs the number checks on a unit that states a game mechanic.
func checkNumbers(kr, zh string, ctx Context) []Issue {
	if !isMechanic(ctx) {
		return nil
	}
	var issues []Issue
	add := func(code string, numbers, found []string) {
		if len(found) == 0 {
			return
		}
		is := ctx.issue(code, ClassStyle, "%s", strings.Join(found, "; "))
		is.Numbers = numbers
		issues = append(issues, is)
	}
	mixed := mixedNumRe.MatchString(kr)
	kr, zh = mechanicText(kr), mechanicText(zh)
	if !mixed {
		numbers, found := numberProblems(kr, zh)
		add(CodeNumberMismatch, numbers, found)
	}
	numbers, found := thresholdProblems(kr, zh)
	add(CodeThresholdMismatch, numbers, found)
	return issues
}

// HasNumbers reports whether text writes each of numbers as a number of its
// own (20 is not in 120).
func HasNumbers(text string, numbers []string) bool {
	have := numRe.FindAllString(thousandRe.ReplaceAllString(text, "$1$2"), -1)
	return !slices.ContainsFunc(numbers, func(n string) bool { return !slices.Contains(have, n) })
}

// numberProblems compares the numbers of two mechanicText texts. It returns
// the KR numbers in question and a description of each problem:
//
//   - KR has a number the translation does not, and the translation one that
//     KR does not: one stands for the other. A number that is only missing is
//     no problem of its own, since a translation may merge two clauses.
//   - a cap (최대 N) without its number;
//   - more limits per turn or battle (턴당 N회) than the translation has.
func numberProblems(kr, zh string) (numbers, found []string) {
	put := func(n string) {
		if !slices.Contains(numbers, n) {
			numbers = append(numbers, n)
		}
	}
	zhNums := numRe.FindAllString(zh, -1)
	missing, extra := multisetDiff(numRe.FindAllString(kr, -1), zhNums)
	missing, extra = dropReworded(kr, zh, missing, extra)
	if len(missing) > 0 && len(extra) > 0 {
		for _, n := range missing {
			put(n)
		}
		found = append(found, fmt.Sprintf("KR has %s where the translation has %s", strings.Join(missing, ", "), strings.Join(extra, ", ")))
	}

	caps := map[string]int{}
	var order []string
	for _, m := range capRe.FindAllStringSubmatch(kr, -1) {
		if caps[m[1]]++; caps[m[1]] == 1 {
			order = append(order, m[1])
		}
	}
	for _, n := range order {
		if slices.Contains(numbers, n) || inWords(zh, n) || countOf(zhNums, n) >= caps[n] {
			continue
		}
		put(n)
		found = append(found, fmt.Sprintf("the cap 최대 %s of KR is missing", n))
	}

	limits := perKRRe.FindAllStringSubmatch(kr, -1)
	if has := len(perZHRe.FindAllString(zh, -1)); has < len(limits) {
		var quoted []string
		for _, m := range limits {
			put(m[1])
			quoted = append(quoted, m[0])
		}
		found = append(found, fmt.Sprintf("KR has %d limit(s) per turn or battle (%s) where the translation has %d", len(limits), strings.Join(quoted, ", "), has))
	}
	return numbers, found
}

// dropReworded returns missing and extra, the numbers only KR and only the
// translation has, without those that say the same thing in another way.
func dropReworded(kr, zh string, missing, extra []string) ([]string, []string) {
	missing, extra = slices.Clone(missing), slices.Clone(extra)
	// 10 미만 is up to 9, 5 초과 is from 6, unless the translation names the
	// bound as KR does.
	for _, m := range boundRe.FindAllStringSubmatch(kr, -1) {
		n, err := strconv.Atoi(m[1])
		if err != nil || strictAt(zh, m[1]) {
			continue
		}
		switch m[2] {
		case "미만":
			n--
		case "초과":
			n++
		default:
			continue
		}
		i, j := slices.Index(missing, m[1]), slices.Index(extra, strconv.Itoa(n))
		if i >= 0 && j >= 0 {
			missing, extra = slices.Delete(missing, i, i+1), slices.Delete(extra, j, j+1)
		}
	}
	for _, m := range timesRe.FindAllStringSubmatch(kr, -1) {
		if i := slices.Index(missing, m[1]); i >= 0 {
			missing = slices.Delete(missing, i, i+1)
		}
	}
	missing = slices.DeleteFunc(missing, func(n string) bool { return inWords(zh, n) })
	return missing, extra
}

// strictRe matches a comparison that leaves the number behind it out.
var strictRe = regexp.MustCompile(`(?:^|[^不])(?:高於|超過|大於|低於|少於|小於|不足|未滿)[^\d\n，。；,;]*(\d+(?:\.\d+)?)`)

// strictAt reports whether zh compares something with n itself (高於5層).
func strictAt(zh, n string) bool {
	return slices.ContainsFunc(strictRe.FindAllStringSubmatch(zh, -1), func(m []string) bool { return m[1] == n })
}

// inWords reports whether zh has the Chinese numeral of n.
func inWords(zh, n string) bool { return strings.ContainsAny(zh, zhNumerals[n]) }

func countOf(list []string, s string) int {
	n := 0
	for _, x := range list {
		if x == s {
			n++
		}
	}
	return n
}

// bound says how a translation can put a KR threshold on the wrong side.
type bound struct {
	symbol, wrong string
	before        *regexp.Regexp // the wording in front of the number, when wrong
	after         *regexp.Regexp // the wording behind the number, when wrong; nil for none
	notAfter      *regexp.Regexp // the wording behind the number that makes before right
}

// Up to maxBoundGap characters without a digit may stand between a comparison
// and its number (高於〓強度6級, 少於最大值的20%).
const maxBoundGap = 6

var bounds = map[string]bound{
	"이상": {symbol: "≥", wrong: ">",
		before:   regexp.MustCompile(`(?:^|[^不])(?:高於|超過|大於|多於)([^\d\n，。；,;]*)$`),
		notAfter: regexp.MustCompile(`^[^\d\n，。；,;]{0,3}(?:以上|或更多)`)},
	"이하": {symbol: "≤", wrong: "<",
		before:   regexp.MustCompile(`(?:^|[^不])(?:低於|少於|小於|不足)([^\d\n，。；,;]*)$`),
		notAfter: regexp.MustCompile(`^[^\d\n，。；,;]{0,3}(?:以下|或更少)`)},
	"미만": {symbol: "<", wrong: "≤",
		before: regexp.MustCompile(`(?:不高於|不超過|不多於|不大於)([^\d\n，。；,;]*)$`)},
	"초과": {symbol: ">", wrong: "≥",
		before: regexp.MustCompile(`(?:不低於|不少於|至少)([^\d\n，。；,;]*)$`),
		after:  regexp.MustCompile(`^(?:%|[級層回點名個])?以上`)},
}

// inclusiveRe matches the words between a comparison and its number that take
// the number in (高於目標至少3點, 大於等於4).
var inclusiveRe = regexp.MustCompile(`至少|等於|不低於|不少於`)

// thresholdProblems finds the thresholds of kr (N 이상, 이하, 미만, 초과) that
// zh draws on the other side of N: 3 이상 as 高於3. Line by line when both
// texts have as many lines. It returns the numbers and a description of each.
func thresholdProblems(kr, zh string) (numbers, found []string) {
	zh = strings.ReplaceAll(zh, " ", "")
	krLines, zhLines := strings.Split(kr, "\n"), strings.Split(zh, "\n")
	for i, line := range krLines {
		text := zh
		if len(krLines) == len(zhLines) {
			text = zhLines[i]
		}
		all := boundRe.FindAllStringSubmatch(line, -1)
		for _, m := range all {
			n, b := m[1], bounds[m[2]]
			if slices.Contains(numbers, n) || restoredTo(line, n) || notPast(line, m[0]) ||
				slices.ContainsFunc(all, func(o []string) bool { return o[1] == n && o[2] != m[2] }) {
				continue
			}
			if strings.Contains(line, "초과된") && m[2] == "이상" && rightSomewhere(text, n) {
				continue // the amount above the bound is named too
			}
			if b.wrongIn(text, n) {
				numbers = append(numbers, n)
				found = append(found, fmt.Sprintf("KR says %s %s (%s %s) but the translation says %s %s", n, m[2], b.symbol, n, b.wrong, n))
			}
		}
	}
	return numbers, found
}

// restoredTo reports whether line sets the value to the bound itself (10
// 이하면, 10으로 회복): which side the bound is on changes nothing.
func restoredTo(line, n string) bool {
	for _, end := range []string{"까지", "으로", "로 "} {
		if strings.Contains(line, " "+n+end) {
			return true
		}
	}
	return false
}

// notPastRe matches what follows a bound that a value does not pass (30
// 초과로 올라가지 않음): 不會升至30以上 says so well enough.
var notPastRe = regexp.MustCompile(`^(?:으로|로|가|이)[^,.)]*(?:않|못|없|불가)`)

func notPast(line, threshold string) bool {
	_, rest, _ := strings.Cut(line, threshold)
	return notPastRe.MatchString(rest)
}

// rightSomewhere reports whether text says at least n in so many words.
func rightSomewhere(text, n string) bool {
	for _, w := range []string{"不低於", "不少於", "至少"} {
		if strings.Contains(text, w+n) {
			return true
		}
	}
	return false
}

// wrongIn reports whether text draws the bound at n on the wrong side.
func (b bound) wrongIn(text, n string) bool {
	for _, loc := range numRe.FindAllStringIndex(text, -1) {
		if text[loc[0]:loc[1]] != n {
			continue
		}
		head, tail := text[:loc[0]], text[loc[1]:]
		if b.after != nil && b.after.MatchString(tail) && !strings.HasSuffix(head, "超過") {
			return true
		}
		m := b.before.FindStringSubmatch(head)
		if m == nil || len([]rune(m[1])) > maxBoundGap || inclusiveRe.MatchString(m[1]) {
			continue
		}
		if b.notAfter == nil || !b.notAfter.MatchString(tail) {
			return true
		}
	}
	return false
}
