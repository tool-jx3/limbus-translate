package validate

import (
	"slices"
	"testing"
)

const (
	mechFile    = "Skills_personality-01.json"
	mechPointer = "/dataList/1/levelList/0/desc"
)

func mechIssue(kr, zh, code string) *Issue {
	for _, is := range Check(kr, zh, Context{File: mechFile, Pointer: mechPointer, Existing: true}) {
		if is.Code == code {
			return &is
		}
	}
	return nil
}

func TestNumberMismatch(t *testing.T) {
	for _, tc := range []struct {
		name, kr, zh string
		want         []string // the KR numbers in question; nil when there is no issue
	}{
		{"a number is another number",
			"합 진행 시 기본 위력 +1, 가하는 피해량 +20%", "拚點時，使自身的基礎威力 +1，且造成的傷害 +0%", []string{"20"}},
		{"a divisor is another number",
			"합 위력 (속도/2)만큼 증가 (최대 3).", "則使自身的拚點威力+(速度值÷3)(最多+3)。", []string{"2"}},
		{"a decimal is a number of its own",
			"10당, 피해량 +1.5% (최대 30%)", "每帶有10層，使自身造成的傷害+1%(最多+30%)", []string{"1.5"}},
		{"a number inside a tag pair",
			"자신의 [Breath] 횟수 <style=\"highlight\">2</style> 증가", "使自身獲得1回 [Breath]<style=\"highlight\"></style>", []string{"2"}},
		{"the cap is left out",
			"공격 레벨이 증가 (최대 8)", "使該技能的攻擊等級提升", []string{"8"}},
		{"one of two equal caps is left out",
			"4당 코인 위력 +1 (최대 2)\n3당 최종 위력 +1 (최대 2)", "每帶有4級，硬幣威力+1 (最多+2)\n每帶有3回，最終威力+1", []string{"2"}},
		{"the limit per turn is left out",
			"수비 스킬 사용 시 횟수 1 감소 (턴당 1회)", "使用守備技能時，將使本效果回數減少1回", []string{"1"}},
		{"one of two limits is left out",
			"피격 시 [Sinking] 3 부여 (턴당 3회)\n[Protection] 1 얻음 (전투당 1회)", "受擊時增加3級 [Sinking](每回合最多3次)\n獲得1層 [Protection]", []string{"3", "1"}},
		{"the next number is no rewording where the bound itself is there",
			"5 초과라면, (수치 - 5)만큼 얻음", "層數高於5時，獲得(6 - 層數)層", []string{"5"}},

		{"the same numbers in another order",
			"턴 종료 시 [Burst] 3 부여 (최대 5)", "最多5級：回合結束時施加3級 [Burst]", nil},
		{"below 10 as up to 9",
			"횟수가 5 이상 10 미만이면, 횟수가 10으로 증가", "若回數在5～9回之間，則使回數變為10回", nil},
		{"below 15 as up to 14 next to at least 15",
			"15 이상이면 변경\n7 이상, 15 미만이면, 전부 소모", "不低於15回，則改變\n在7~14回之間，則消耗所有", nil},
		{"not below 1 as not down to 0",
			"체력이 1 미만으로 감소하지 않음", "無法使自身體力降低至0點", nil},
		{"above 5 as from 6",
			"5 초과라면, 피해량 +10%", "6層以上時，傷害+10%", nil},
		{"times two as +100%",
			"이번 턴에 2배로 얻음 (최대 5)", "本回合獲得量+100%(最多5層)", nil},
		{"an ordinal as a Chinese numeral",
			"2차 심사. 피해량 +1%", "第二輪審查。傷害+1%，共1次", nil},
		{"a small number as a Chinese numeral",
			"아군 2명에게 [Agility] 3 부여 (최대 3)", "對兩名友方單位施加3層 [Agility](最多3層)", nil},
		{"digits that a placeholder starts",
			"피해량 +{0}0% (최대 10)", "傷害+{0}0%(最多100%)", nil},
		{"digits of an ID",
			"[Skill12] 3 부여", "施加3層 [Skill12]", nil},
		{"a thousands separator",
			"피해 1,000", "傷害1000", nil},
		{"the limit per turn as within each single turn",
			"턴당 최대 2회 사용 가능", "每1回合內最多使用2次", nil},
		{"the limit per battle as per stage",
			"체력을 회복 (전투당 1회)", "恢復體力(每關卡最多1次)", nil},
		{"the limit per battle as per encounter",
			"[Breath]을 얻음 (전투당 1회)", "獲得 [Breath](每回遭遇戰最多1次)", nil},
		{"the limit per turn as within this turn only",
			"이번 턴에 사용 가능 횟수가 턴당 2회로 증가", "僅限本回合，使次數上限提升至2次", nil},
		{"the limit per turn as once each turn",
			"[Breath] 1 얻음 (턴당 1회)", "獲得1級 [Breath](每回合最多1次)", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			is := mechIssue(tc.kr, tc.zh, CodeNumberMismatch)
			if tc.want == nil {
				if is != nil {
					t.Fatalf("unexpected issue: %s", is.Message)
				}
				return
			}
			if is == nil {
				t.Fatal("no issue")
			}
			if is.Severity != SeverityWarn {
				t.Errorf("severity = %s, want warn", is.Severity)
			}
			if !slices.Equal(is.Numbers, tc.want) {
				t.Errorf("numbers = %q, want %q", is.Numbers, tc.want)
			}
		})
	}
}

func TestThresholdMismatch(t *testing.T) {
	for _, tc := range []struct {
		name, kr, zh string
		want         []string
	}{
		{"at least as above", "수치가 3 이상이면 강화 상태가 됨", "層數高於3時，獲得強化", []string{"3"}},
		{"at least as exceeding", "사망 3명 이상이면, 소멸", "當陣亡單位超過3名時，解除", []string{"3"}},
		{"at least before an ID", "대상의 [Breath]이 6 이상이면, 기본 위력 +3", "若目標的 [Breath] 強度高於6級，基礎威力+3", []string{"6"}},
		{"at most as below", "체력이 20% 이하면, 피해량 +80%", "體力少於最大值的20%，傷害+80%", []string{"20"}},
		{"below as at most", "정신력이 40 미만이면, 정신력 4 회복", "理智值不高於40點時，恢復4點理智值", []string{"40"}},
		{"above as at least", "내성 1 초과로 공격 적중 시", "攻擊命中時，抗性為1以上", []string{"1"}},
		{"only the line that is wrong", "3 이상이면 A\n4 이상이면 B", "不低於3時A\n高於4時B", []string{"4"}},

		{"at least", "수치가 3 이상이면", "層數不低於3時", nil},
		{"higher than the target by at least", "속도가 대상보다 3 이상 높으면", "速度值高於目標至少3點", nil},
		{"higher than the target by N and more", "속도가 대상보다 3 이상 높으면", "速度值高於目標3點及以上", nil},
		{"higher than the target by N or more", "속도가 대상보다 5 이상 빠르면", "速度值高於目標5點或以上", nil},
		{"greater than or equal", "수치가 4 이상이면, 사망", "層數大於等於4，則陣亡", nil},
		{"at most", "수치가 5 이하면", "層數不高於5時", nil},
		{"below", "수치가 5 미만이면", "層數低於5時", nil},
		{"both bounds on one line", "3 이상이면 A, 3 초과면 B", "不低於3時A，高於3時B", nil},
		{"restored to the bound itself", "체력이 10 이하면, 10으로 회복함", "體力值少於10點，則恢復至10點", nil},
		{"raised to the bound itself", "정신력이 15 미만이면, 정신력을 15까지 회복", "理智值不高於15點，則恢復至15點", nil},
		{"what exceeds the bound", "5 이상이면, 초과된 충전마다 +20%", "不低於5層，則超過5層的每有1層+20%", nil},
		{"not raised above the bound", "정신력 회복 (이 효과로 정신력이 30 초과로 올라가지 않음)", "恢復理智值(無法增加至30以上)", nil},
		{"above, before a clause that is not", "5 초과라면, 피해를 입지 않음", "層數不低於5時，不受傷害", []string{"5"}},
		{"a longer number", "수치가 3 이상이면", "層數不低於3時，高於30時", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			is := mechIssue(tc.kr, tc.zh, CodeThresholdMismatch)
			if tc.want == nil {
				if is != nil {
					t.Fatalf("unexpected issue: %s", is.Message)
				}
				return
			}
			if is == nil {
				t.Fatal("no issue")
			}
			if is.Severity != SeverityWarn {
				t.Errorf("severity = %s, want warn", is.Severity)
			}
			if !slices.Equal(is.Numbers, tc.want) {
				t.Errorf("numbers = %q, want %q", is.Numbers, tc.want)
			}
		})
	}
}

// The numbers of a story, a name or a label are no game mechanics: writers
// may put them in words.
func TestNumberChecksOnlyMechanics(t *testing.T) {
	kr, zh := "피해량 +20%, 3 이상이면", "傷害 +0%，高於3時"
	for _, tc := range []struct {
		file, pointer string
		want          bool
	}{
		{"Skills.json", "/dataList/1/levelList/0/coinlist/0/coindescs/1/desc", true},
		{"Passive_Ego.json", "/dataList/1/desc", true},
		{"Passives.json", "/dataList/1/summary", true},
		{"Bufs-a1c9p3.json", "/dataList/1/summary", true},
		{"BattleKeywords.json", "/dataList/1/desc", true},
		{"EGOgift_MirrorDungeon.json", "/dataList/1/simpleDesc/0/simpleDesc", true},
		{"PanicInfo-exme.json", "/dataList/1/panicDescription", true},
		{"PanicInfo-exme.json", "/dataList/1/lowMoraleDescription", true},
		{"Skills.json", "/dataList/1/levelList/0/name", false},
		{"StoryData/S812A.json", "/dataList/1/content", false},
		{"Skills.json", "", false},
	} {
		n := 0
		for _, is := range Check(kr, zh, Context{File: tc.file, Pointer: tc.pointer}) {
			if is.Code == CodeNumberMismatch || is.Code == CodeThresholdMismatch {
				n++
			}
		}
		if want := map[bool]int{true: 2, false: 0}[tc.want]; n != want {
			t.Errorf("%s %s: %d number issues, want %d", tc.file, tc.pointer, n, want)
		}
	}
}
