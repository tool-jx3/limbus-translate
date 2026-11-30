# 狀態的「強度」「回數」「層數」

2026-11-28。依據是 2026-11-26 版的 `GameAssembly.dll` 與 `global-metadata.dat`（這一版 metadata 沒有加密，見 [method/](method/README.md)），以及 2026-11-26 版的靜態資料包。語言包是 `raw-20261126`，譯文是 `tw` 的 `raw-20261126` 建置（`75150b17`）。位址都是 11-26 版的 RVA。

「確認」＝反組譯或資料裡直接讀到；「推定」＝有依據但沒有直接讀到。

## 先講結論

- 遊戲只在**一個地方**替狀態的數字加標題：角色資訊裡的狀態詳細框（`UnitInformationBuffDetailBox`）。戰鬥中的狀態圖示、資訊欄的狀態列表都只有數字，沒有標題。
- 詳細框有兩列，標題由靜態資料的**兩個事實**決定，沒有逐個狀態指定的標題：
  - 第一列一定顯示，數值是 `stack`。狀態的分類（`categoryKeywordList`）含 `SIN` 時標題是 `BattleUIText` 的 `power`（위력／威力／Potency／**強度**），否則是 `stack`（스택／スタック／Stack／**層數**）。
  - 第二列數值是 `turn`，標題 `ability_turn`（횟수／回数／Count／**回數**），只有狀態的類別（`buffClass`）繼承自 `CountableBuff` 時才顯示。
- 依 11-26 的靜態資料分類：**強度＋回數** 28 個（燒傷、流血、震顫與 12 種變體、破裂、沉淪、呼吸法、充能與 9 種特殊充能）；**層數＋回數** 19 個（煙氣、光牌、蝶、玫瑰之楔、時間租賃、這版新增的第四根火柴等）；**只有層數** 2,117 個（迅捷、守護、束縛、易損等都在這裡）。另有 46 個 id 只在語言包裡、靜態資料沒有，不是實際會出現的狀態（第 6 節）。和 11-12 版相比，既有狀態的分類都沒變。
- 專案指引的寫法（`1級 [Laceration] 強度`、`1回 [Laceration]`、`1層 [Vulnerable]`）和遊戲的分類一致，但**沒有說哪些狀態有「強度」**。「層數＋回數」那 19 個狀態，譯文原本有 74 處寫「級…強度」、24 處寫「層」，兩種都有；2026-11-29 用靜態資料逐處核對：74 處都無誤，24 處裡有 15 處其實是回數（已修正），真正把第一個數字寫成「層」的只剩 3 個狀態 9 處。官方的狀態說明把它們的第一個數字叫「위력／Potency」，詳細框卻顯示「스택／Stack」。這要由你決定一種寫法（第 5 節）。
- 另外找到 20 處譯文的量詞和遊戲的分類不合，多半是誤譯（第 5 節）。
- **11-26 新增**：狀態被移除時，角色頭上會飄「名稱 - N」（以前只有獲得時的「名稱 + N」）。狀態名稱要能自然地接在「 + 3」「 回數 + 2」「 - 1」前面。

## 1. 規則與依據

| 列 | 標題 | 何時顯示 | 數值 |
|---|---|---|---|
| 第一列 | 分類含 `SIN` → `power`；否則 → `stack` | 一定 | `stack` |
| 第二列 | `ability_turn` | 類別繼承自 `CountableBuff` | `turn` |

| 主張 | 位置 | 狀態 |
|---|---|---|
| `Init` 讀 `power`、`stack`、`ability_turn` 三個文字 id（字串常值 #32728、#33811、#26692），存成兩個候選標題與第二列標題 | `UnitInformationBuffDetailBox.Init` 0x12AF360 | 確認 |
| `SetData` 依 `IsSinBuff()` 在 `power` 與 `stack` 之間選第一列標題；第二列的標題與數值依「是否可計回數」顯示或隱藏 | `UnitInformationBuffDetailBox.SetData` 0x12AF680 | 確認 |
| `IsSinBuff` ＝分類清單非空且含 `BUFF_CATEGORY_KEYWORD` 的 1（`SIN`） | `BuffInfo.IsSinBuff` 0x1E8B380 | 確認 |
| 分類清單原樣取自靜態資料的 `categoryKeywordList` | `BuffModel..ctor` 0x1E8BBA0 | 確認 |
| 「可計回數」＝執行期的狀態物件是 `CountableBuff`（或子類別）；物件由 `buffClass` 字串建立 | `BuffInfo..ctor` 0x1E89200、`TypeGetterUtils.GetBuffClass` 0x1E4DDF0 | 確認（型別檢查讀反編譯結果，是標準寫法） |
| `CountableBuff` 的子類別：`SinBuff`、`ChargeSinBuff`、`CollapsableSinBuff`、`VariableSinBuff`、`UsedTurnReportSinBuff`、`CountableBuffNoRefreshTurn`、`CountableBuffWithCustomDescParams`、`SinkingWhite`、`TimeRentalTwo`、`TimeRentalTwoPersonality`、`TimeSuspend` | 型別宣告 | 確認 |
| 沒寫上限時，`maxStack`、`maxTurn` 都是 99 | `BuffStaticData..ctor` 0x1AE2030 | 確認 |
| 以上方法與 11-12 版逐位元組相同（去掉位址後） | 兩版反組譯比對 | 確認 |

`SIN` 與「可計回數」是兩個獨立的條件，理論上有四種組合；資料裡只用到三種，沒有「只有強度」的狀態。

遊戲內部一律把兩個數字叫 `stack` 與 `turn`；「強度」只是 `SIN` 狀態的 `stack` 在畫面上的名稱，「回數」是 `turn` 的名稱。

## 2. 相關的介面文字

都在 `BattleUIText`，其他介面文字檔沒有這類標題。

| id | KR | JP | EN | 現行譯文 | 誰讀 |
|---|---|---|---|---|---|
| `power` | 위력 | 威力 | Potency | 強度 | 詳細框第一列（`SIN` 狀態） |
| `stack` | 스택 | スタック | Stack | 層數 | 詳細框第一列（其他狀態） |
| `ability_turn` | 횟수 | 回数 | Count | 回數 | 詳細框第二列；角色頭上的飄字（第 4 節） |
| `continuous_turn` | 지속 턴 | 持続ターン | Turns | 持續時長 | **程式沒有讀**（可能在 prefab 上，或根本沒用到；未查） |
| `SinkingWhite_stack`／`_turn` | 산나비／죽은나비 | 生きた蝶／死んだ蝶 | The Living／The Departed | 生蝶／亡蝶 | 只用在飄字，取代狀態名稱 |
| `BulletLament_stack`／`_turn` | 산나비(탄환)／죽은나비(탄환) | … | The Living(Ammo)／The Departed(Ammo) | 生蝶（彈藥）／亡蝶（彈藥） | 同上 |

- 詳細框的標題與數值是兩個分開的文字元件，數值是不帶符號、單位與上限的整數。所以 `power`、`stack`、`ability_turn` 要寫成**單純的名詞**，不加冒號、量詞或 `{0}`。現行譯文符合。

## 3. 分類

| 詳細框顯示 | 個數 | 類別 |
|---|---|---|
| **強度＋回數** | 28 | `SinBuff` 17、`UsedTurnReportSinBuff` 9、`ChargeSinBuff` 1、`CollapsableSinBuff` 1，全部有 `SIN` |
| **層數＋回數** | 19 | `CountableBuff` 14、`CountableBuffWithCustomDescParams` 1、`SinkingWhite`、`TimeRentalTwo`、`TimeRentalTwoPersonality`、`TimeSuspend` 各 1 |
| **只有層數** | 2,117 | `NonvolatileBuff` 1,140、`VolatileBuff` 547（含恐慌狀態）、`VariableBuff` 294、`TypoOnlyBuff` 65、其他 71；`ActivatedEgoPassive` 連數字都不顯示 |
| 靜態資料沒有 | 46 | 只在語言包裡，見第 6 節 |

逐個 id 的結果在 [data/buff-quantities.tsv](data/buff-quantities.tsv)（id、類別、是否可計回數、是否 `SIN`、詳細框顯示什麼、上限、所在的 KR 檔）。

**強度＋回數（28）**：燒傷 `Combustion`、流血 `Laceration`、震顫 `Vibration` 與 12 種變體（`VibrationBleeding`、`VibrationChain`、`VibrationChainPersonality`、`VibrationCollapse`、`VibrationContinue`、`VibrationCrack`、`VibrationDistribution`、`VibrationEcho`、`VibrationFocusing`、`VibrationIgnition`、`VibrationNesting`、`VibrationSpring`）、破裂 `Burst`、沉淪 `Sinking`、呼吸法 `Breath`、充能 `Charge`，以及特殊充能 `ChargeBodyArt`（人體材料）、`ChargeKhaki`／`ChargeKhakiAlly`（漂流慣性）、`ChargeNoir`／`ChargeNoirAlly`（保存）、`ChargeRouge`／`ChargeRougeAlly`（脈動）、`NoirShield`、`ThePowerOfLoveAndHate`（愛/憎惡）。

**層數＋回數（19）**：

| id | KR | 現行譯文 | 上限（層數／回數） |
|---|---|---|---|
| `Smoke` | 연기 | 煙氣 | 10／5 |
| `RoseWedge` | 장미 쐐기 | 玫瑰之楔 | 10／4 |
| `HanafudaCombo` | 광【光】 | 光牌 | 5／3 |
| `CondensedBloodRefraction` | 용혈[龍血] | 龍血 | 50／50 |
| `FaustFlameMothEmber` | 잔불 | 餘火 | 3／6 |
| `HideBlackYarn` | 검은 물 웅덩이 | 黑水窪 | 6／2 |
| `HornetPoison` | 궁니르 공명 | 岡格尼爾共鳴 | 99／99 |
| `NoirShieldUp` | 검은 신의 가호 | 漆黑之神的加護 | 999／99 |
| `PowerOfLoveAndJustice` | 사랑/정의 | 愛/正義 | 99／99 |
| `BulletLament` | 산나비·죽은나비 | 生蝶．亡蝶 | 20／20 |
| `BulletPropellantSpecial` | 맹호표탄 | 猛虎標彈 | 6／18 |
| `SinkingWhite` | 나비 | 蝶 | 15／15 |
| `TimeRentalTwo` | T사의 시간 대여 | T公司的時間租賃 | 99／99 |
| `TimeRentalTwoPersonality` | 시간 대여 | 時間租賃 | 99／99 |
| `TimeSuspend` | 시간 유예 | 時間延付 | 99／99 |
| `BurningMatch`（11-26 新增） | 4번째 성냥불 | 第四根火柴 | 100／4 |
| `CanvasA`、`CompletedCanvasA`、`ArtworkBodyArt01` | （語言包沒有） | — | 99／10、99／1 |

這些有的也帶別的分類（`SinkingWhite` 帶 `SINKING`、`PowerOfLoveAndJustice` 帶 `CHARGE`、子彈類帶 `BULLET`），但只有 `SIN` 會讓標題變成「強度」。

## 4. 程式組出來的字

- **狀態說明**：程式只代入數字。`Bufs*` 的 `desc` 依 `SIN` 與否代入 `(stack)`、`(stack, turn)` 或充能的 `(stack, turn, usedTurn)`，其餘文字都來自語言包（[08](08-placeholders.md) 第 3 節，這一版沒變）。
- **角色頭上的飄字**（`BattleUnitView.ViewAbilityTextTypo` 0x12F5D10，確認）：

  | 情況 | 組成 | 例 |
  |---|---|---|
  | 層數或強度變化 | `Bufs` 的 `name` ＋空格＋符號＋空格＋數字 | `燒傷 + 3` |
  | 回數變化 | `name` ＋空格＋`ability_turn`＋空格＋符號＋空格＋數字 | `燒傷 回數 + 2` |
  | `SinkingWhite`、`BulletLament` | `<id>_stack` 或 `<id>_turn` 取代名稱，不加 `ability_turn` | `生蝶 + 3` |

  - 符號：獲得時是 `+`。**11-26 新增**移除時的 `-`（新類別 `AbilityTriggeredData_RemoveBuff`，`AbilityBase` 有 16 處移除狀態的呼叫會產生它）。
  - 所以 `ability_turn` 也是接在名稱後面的詞，寫「回數」可以，寫「回」就不通；狀態名稱要能自然地接在「 + 3」「 回數 + 2」「 - 1」前面。
  - 實際畫面的樣子（空格、`-` 的顏色）沒有截圖確認。

## 5. 譯文與官方文字的對照

**官方怎麼寫**：

- KR 在 `[X]` 後面的數字通常不加名稱（`[X] N 부여`）；需要指名時才寫 위력 或 횟수。**沒寫名稱的數字不一定是第一個數字**：時間租賃、時間延付的 `[X] N 얻음／부여`，靜態資料給的是回數（`turn` N、`stack` 0），之後每回合第一個數字 +1、回數 −1。時間租賃已用遊戲畫面驗證（第 5 節）；這**不能類推到其他狀態**，其他沒寫名稱的數字要逐處查（第 6 節第 4 項）。「只有層數」的狀態，KR 從不寫 스택 或 층。JP 同 KR。
- EN 在回數增加時一律寫 `Count`，「只有層數」的狀態寫 `Stack`。
- **「層數＋回數」的狀態，官方自己的說明把第一個數字叫「위력／威力／Potency」**：例如煙氣「위력 최댓값: 10 / 횟수 최댓값: 5」、蝶「산나비(위력)」。詳細框卻顯示「스택／Stack」。EN 這組也有幾處寫 `Stack`，並不一致。

**現行譯文**（「強度」＝`級…強度`，「回」＝`N回`／`回數`，「層」＝`N層`／`層數`）：

| 遊戲的分類 | 遊戲顯示 | 現行譯文 | 一致嗎 |
|---|---|---|---|
| 強度＋回數（28 個） | 強度＋回數 | 強度 10,033 處、回 6,787 處；層 13 處 | 13 處不合 |
| 只有層數（2,117 個） | 層數 | 層 8,398 處；回 3 處、強度 4 處 | 7 處不合 |
| 層數＋回數（19 個） | **層數**＋回數 | 強度 74 處、回 58 處、層 24 處（其中 15 處其實是回數，2026-11-29 已修正） | **要決定寫法** |

**不合的 20 處**（多半是誤譯；完整清單見第 7 節的 `buff-wording-conflicts.tsv`）。**2026-11-28 已修正其中 19 處**（另含 `[Poison]` 同一句裡正則沒抓到的一處），寫成人工調整 `rules/adjustments/2026-11-28-buff-quantity.yaml`（18 個單位）；`[ThreadDye]` 那一處官方三語自己就寫「위력／Potency」，沒有動：

- `SIN` 狀態寫成「層」13 處，多半是把 KR 的 횟수（應寫「回」）或沒標名稱的強度（應寫「級…強度」）譯成了「層」：`EGOgift_MirrorDungeon` 的 19060、9121（`[Burst] 層數`）、9125、9126（`[Sinking] 層數`）、9132（`3層 [Charge]`）；`Passives_Abnormality-mr7-extreme` 139004（`7層 [Combustion]`）；`Skills_Abnormality-a1c7p3` 837404（`2層 [Breath]`）；`Skills_Abnormality-a1c8p2` 116002（`[Charge] 層數`、`10層 [Charge]`）；`Skills_Abnormality-a1c8p3` 115203；`Skills_Enemy-a1c7p2` 9015902；`Skills_Enemy-a1c8p2` 9020604；`Skills_personality-12` 1121204。
- 「只有層數」的狀態寫成「回」3 處：`EGOgift_MirrorDungeon-EventTheme_2` 9777（`2回 [AttackDown]`）、`EGOgift_MirrorDungeon` 19062（`2回 [Agility]`）、`Skills_personality-03` 1031102（`[DianxueDonQuixote] 回數`）。
- 「只有層數」的狀態寫成「強度」4 處：`Skills_personality-04` 1041603（`[NoirSuitAlly] 強度` 2 處）、`Passives_Enemy-a1c8p1` 9102203（`[Poison] 強度`）、`Passives_Abnormality-a1c10p2` 151903（`[ThreadDye] 強度`；這一處官方三語也寫 위력／威力／Potency）。

**「層數＋回數」那 19 個要決定一種寫法**：

- 現況：煙氣 39、光牌 15、蝶 10、龍血 5、玫瑰之楔 3、生蝶．亡蝶 1、第四根火柴 1 處寫「級…強度」（第四根火柴自己的說明也寫「強度/回數最大值」，照官方）；漆黑之神的加護、餘火、愛/正義共 9 處寫「層」。時間租賃、時間延付、T公司的時間租賃原本寫「層」的 15 處其實是回數，已修正（見下）。
- 選項 A，照畫面：「N層 [X]」＋「N回 [X]」。和詳細框一致，玩家看到的標題與技能文字相同。
- 選項 B，照官方說明：「N級 [X] 強度」＋「N回 [X]」。和這些狀態自己的說明（「強度上限」）一致，但和詳細框的「層數」不同。
- 決定後寫進 `guides/shared/skill-text.md`「強度、回數、層數」：「強度」只用於上面 28 個 `SIN` 狀態，這 19 個依決定的寫法。

**這 19 個逐項**（`raw-20261126` 與 `tw` 的 `raw-20261126` 建置）：

- 「自己的說明」是該狀態的 `Bufs` 說明怎麼稱呼第一個數字（KR／EN／譯文）。
- 「其他文字的譯法」是技能、被動、飾品等譯文裡，這個狀態的量詞各出現幾次。

| id | 名稱（KR／譯文） | 上限（層數／回數） | 自己的說明 | 其他文字的譯法：強度／層／回 | 出現在 |
|---|---|---|---|---|---|
| `Smoke` | 연기／煙氣 | 10／5 | 위력／Potency／強度 | **39**／0／18 | `Skills_Enemy-walpu5`、`Passives_Enemy-walpu5`、`PanicInfo-walpu5` |
| `HanafudaCombo` | 광【光】／光牌 | 5／3 | 위력／Potency、Stack／強度、層 | **15**／0／1 | `Skills_personality-08`、`Passives` |
| `SinkingWhite` | 나비／蝶 | 15／15 | 위력（「산나비(위력)」）／Value、Potency／強度 | **10**／0／10 | `Skills_Ego_Personality-01`、`-12`、`Passive_Ego` |
| `CondensedBloodRefraction` | 용혈[龍血]／龍血 | 50／50 | 위력／Potency／強度 | **5**／0／8 | `Skills_Abnormality_Refraction6` |
| `RoseWedge` | 장미 쐐기／玫瑰之楔 | 10／4 | 위력／Potency／強度 | **3**／0／12 | `Skills_Ego_Personality-05` |
| `BulletLament` | 산나비·죽은나비／生蝶．亡蝶 | 20／20 | 위력／Potency／強度 | **1**／0／0 | `Passive_Ego` |
| `BurningMatch`（11-26 新增） | 4번째 성냥불／第四根火柴 | 100／4 | 위력／Potency／強度 | **1**／0／1 | `Passive_Ego` |
| `TimeRentalTwoPersonality` | 시간 대여／時間租賃 | 99／99 | 위력／Count、Stack／層 | 0／0／**6**（原寫「層」，其實是回數，已修正） | `Skills_personality-03`、`-09`、`-11` |
| `TimeSuspend` | 시간 유예／時間延付 | 99／99 | 위력／Count、Stack／層數 | 0／0／**6**（同上） | `Skills_personality-03`、`-09`、`-11` |
| `NoirShieldUp` | 검은 신의 가호／漆黑之神的加護 | 999／99 | 위력／Potency、Stack／強度 | 0／**4**／0 | `Skills_Abnormality-a1c10p2` |
| `TimeRentalTwo` | T사의 시간 대여／T公司的時間租賃 | 99／99 | 위력／Count、Stack／層 | 0／0／**9**（3 處原寫「層」，KR 明寫 횟수，已修正） | `Skills_Enemy-tkt`、`Passives_Enemy-tkt` |
| `FaustFlameMothEmber` | 잔불／餘火 | 3／6 | 위력／Potency／強度 | 0／**3**／0 | `Skills_Ego_Personality-02` |
| `PowerOfLoveAndJustice` | 사랑/정의／愛/正義 | 99／99 | 위력／Stack、Potency／層、強度 | 0／**2**／2 | `Skills_Assist-walpu6`、`Passives_Assist-walpu6` |
| `HideBlackYarn` | 검은 물 웅덩이／黑水窪 | 6／2 | 위력／Potency／強度 | 0／0／0 | — |
| `HornetPoison` | 궁니르 공명／岡格尼爾共鳴 | 99／99 | 위력／Potency／強度 | 0／0／0 | — |
| `BulletPropellantSpecial` | 맹호표탄／猛虎標彈 | 6／18 | 위력／Potency／強度 | 0／0／0 | — |
| `CanvasA`、`CompletedCanvasA`、`ArtworkBodyArt01` | （語言包沒有） | 99／10、99／1 | — | 0／0／0 | — |

觀察：

- KR 的狀態說明一律把第一個數字叫「위력」。
- EN 有一半跟著叫 Potency，時間租賃、時間延付卻寫 Stack。
- 譯文的狀態說明大多跟著 KR 寫「強度」。其他文字裡，前 7 個寫「強度」；漆黑之神的加護、餘火、愛/正義寫「層」（愛/正義那 2 處 KR 明寫 위력）。
- **2026-11-29 核對**：把技能文字的每個數字和靜態資料的 `buffData`（`stack`＝第一個數字、`turn`＝回數）對照。
  - 前 7 個：技能文字裡有數字、能和靜態資料比對的 89 處（強度 46、回數 43）全部相符；玫瑰之楔「위력이 추가로 4 증가」3 處是 `…SetStackAsValue…`（`value` 4），也是強度。其餘 28 處是沒有數字的「[X] 強度／回數」，或被動、恐慌、E.G.O 被動等沒有 `buffData` 的文字：KR 明寫 위력／횟수 的照寫；沒寫名稱的有煙氣的被動（`[Smoke] 8 얻음`、`추가로 1 얻음`，譯成強度，屬於上面選項 A／B 的問題）與蝶的 E.G.O 被動（`[SinkingWhite](산나비) 1`、`(죽은나비) 1`，依蝶自己的說明「산나비(위력)」譯成強度與回數）。沒有把回數誤譯成強度的地方。
  - 核對用的是 `method/buffquantities.py check`（第 7 節）。
  - 後 6 個：原本寫「層」的 24 處，時間租賃 6 處、時間延付 6 處、T公司的時間租賃 3 處其實是回數，譯成「層」是誤譯。已修正，寫成人工調整 `rules/adjustments/2026-11-29-buff-count.yaml`（另含時間延付自己說明裡「層數為1回」→「回數為1回」，KR「횟수가 1이면」）。
  - **遊戲畫面驗證（2026-11-29，時間租賃）**：T 公司唐吉訶德第一回合使用防守技能（「若自身未帶有時間租賃，回合結束時獲得 4」，靜態資料 `turn` 4、`stack` 0），沒有帶 T 公司飾品；第二回合開始時詳細框顯示「層數 2、回數 3」。照「給回數 4」推算：獲得時回數 4，層數由 0 補成 1（只給回數、原本沒有第一個數字時，補成 1：`CountableBuff.OverWriteForSinBuff`，見第 6 節第 4 項），同一個回合結束時狀態自己的效果使層數 +1、回數 −1，成為層數 2、回數 3，和畫面一致。照舊譯「獲得4層」則回數為 0，狀態應該消失，和畫面不符。同一張截圖也證實這個狀態的詳細框第一列是「層數」（`stack`），不是「強度」。時間延付的靜態資料給法相同（`turn` 2、`stack` 0），但還沒有截圖驗證。
  - 沒有動、無法用靜態資料確認的：`EGOgift_tktRe` 三個等級的「獲得時間租賃時額外再獲得1層」（KR「1 추가로 얻음」、EN「when gaining a Stack of it」），飾品效果寫在程式裡，靜態資料看不出加的是哪一種數字。
- 選項 A 要改的是前 7 個的 74 處，加上這些狀態自己說明裡的「強度」；選項 B 要改的是漆黑之神的加護、餘火、愛/正義的 9 處，加上時間租賃類說明裡把第一個數字寫成「層」的地方。

### 同一個狀態的第一個數字，不同地方叫法不同（2026-11-30）

以 `tw` 的 `raw-20261126` 建置加上 2026-11-28、11-29 合併的人工調整為準，逐一看每個狀態自己的說明（`Bufs*`、`BattleKeywords*`）和其他文字（技能、被動、飾品等）怎麼稱呼第一個數字。譯文都還沒改，要等選項 A／B 決定。

**「層數＋回數」19 個的現況**（詳細框第一列顯示「層數」）：

| 狀態 | 自己的說明 | 其他文字 | 判斷 |
|---|---|---|---|
| 煙氣、光牌、蝶、龍血、玫瑰之楔、生蝶．亡蝶、第四根火柴 | 強度 | 強度 | 一致（B） |
| 黑水窪、岡格尼爾共鳴、猛虎標彈 | 強度 | 沒有提到數字 | 一致（B） |
| 時間租賃、T公司的時間租賃、時間延付 | 層（「本效果層數增加1層」，KR 위력） | 只提到回數 | 一致（A） |
| **餘火**、**漆黑之神的加護**、**愛/正義** | 強度 | 層 | **同一個狀態兩種叫法** |
| `CanvasA`、`CompletedCanvasA`、`ArtworkBodyArt01` | 語言包沒有 | — | — |

**同一個狀態兩種叫法，逐個**：

1. **餘火** `FaustFlameMothEmber`（`CountableBuff`，層數上限 3、回數上限 6）
   - 自己的說明（`Bufs.json` 574、`BattleKeywords.json` 490）：「最大強度：3」「使本效果強度減少1級」「若本效果強度不低於1級」。KR「최대 위력」「잔불 위력」，EN「Max Potency」。
   - 浮士德 E.G.O 技能（`Skills_Ego_Personality-02`）：第 10 項 3 個等級「對所有攻擊目標施加1層 [FaustFlameMothEmber]」；第 11 項 3 個等級「對隨機目標施加總計3層（第 3 級 6層）的 [FaustFlameMothEmber]（…已帶有最大層數的目標除外）」，EN 寫「maximum [FaustFlameMothEmber] Potency」。
   - 靜態資料：這兩個效果給的都是第一個數字（`stack` 1、3、6，`turn` 0），不是回數誤譯。
2. **漆黑之神的加護** `NoirShieldUp`（`CountableBuff`，層數上限 999）
   - 自己的說明（`Bufs-a1c10p2`、`BattleKeywords-a1c10p2`）：「強度最大值：999」「使部位獲得等同於本效果強度的護盾」「相應使本效果強度減少」。KR「위력 최댓값」「수치」，EN「Max Potency」「equal to Stack」「Lose Stack」。
   - 異想體技能（`Skills_Abnormality-a1c10p2` 35～37）：「使自身獲得999層」「使自身減少150層」「自身每帶有100層」「自身每帶有200層」。KR 沒寫名稱。
   - 靜態資料：`stack` 999（回數 2）、150、100、200，都是第一個數字。
3. **愛/正義** `PowerOfLoveAndJustice`（`CountableBuff`）
   - 自己的說明（`Bufs-walpu6`）：「每帶有1層本效果強度」——一句裡兩種都有。KR「위력 당」，EN「For every Stack」。
   - 支援被動（`Passives_Assist-walpu6` 3）：「使自身獲得1層 [PowerOfLoveAndJustice]」「[PowerOfLoveAndJustice] 層數不低於3層」，KR 明寫「위력을 1 얻음」「위력이 3이면」，EN「Potency」。
   - 支援技能（`Skills_Assist-walpu6` 0、1）的「10回」是回數，正確。

**「只有層數」的狀態也有一個**：

4. **染紗** `ThreadDye`（只有層數，上限 3）
   - 自己的說明（`Bufs-a1c10p2`）：「下回合對自身施加等同於本效果強度的束縛，隨後本效果減少1層」——同一句裡兩種都有。KR「위력 만큼」「1 감소」，EN「equal to Potency」「lose 1 Stack」。
   - 異想體技能（`Skills_Abnormality-a1c10p2` 21～23）：「施加1層」「施加3層」5 處。
   - 異想體被動（`Passives_Abnormality-a1c10p2` 10）：「…增加等同於 [ThreadDye] 強度的數值」，KR「위력」、EN「Potency」（11-28 因官方三語都寫위력而沒改）。
   - 遊戲的詳細框顯示「層數」；官方三語自己就混用 위력 與 스택。

**另外發現：震顫變體把「回數」寫成「層」**（這不是 A／B 的問題，是誤譯）：

震顫的特殊變體是罪孽類（強度＋回數），說明裡的「턴 종료 후 횟수 1 감소」（回合結束後回數減 1，EN「reduce the Count by 1」）譯成了「本效果的層數減少1層」；有的「진동 위력 및 횟수」（強度與回數）譯成「強度與層數」。

| 狀態 | 位置 | 譯文 | KR |
|---|---|---|---|
| 震顫 - 大量出血 `VibrationBleeding` | `Bufs.json` 480、`BattleKeywords.json` 404 | 「本效果的層數減少1層」「本效果強度與層數的增減」 | 횟수 1 감소、진동 위력 및 횟수 |
| 震顫 - 裂痕 `VibrationCrack` | `BattleKeywords.json` 264 | 「本效果的層數減少1層」「本效果強度與層數的增減」 | 同上 |
| 震顫 - 永恆 `VibrationContinue` | `Bufs.json` 343、`BattleKeywords.json` 273 | 「本效果的層數減少1層」 | 횟수 1 감소 |
| 震顫 - 迴響 `VibrationEcho` | `Bufs.json` 341、`BattleKeywords.json` 271 | 「本效果的層數減少1層」（271 是「層數減少1回」） | 횟수 1 감소 |
| 震顫 - 分配 `VibrationDistribution` | `BattleKeywords-tkt.json` 2 | 「本效果的層數減少1回」 | 횟수 1 감소 |

共 8 個單位（2026-11-30 逐處核對更正，原寫 9）。KR「턴 종료 시／후 횟수 1 감소」「진동 위력 및 횟수」、JP「回数が1減少」「振動威力および回数」、EN「reduce the Count by 1」「Tremor Potency/Count」三語都是回數；同一份說明裡提到流血的「流血回數減少1回」譯對了，錯的只有指本效果的部分。依據明確（三語都寫回數，詳細框也顯示回數）。2026-11-30 使用者同意照依據修正：人工調整 `rules/adjustments/2026-11-30-tremor-count.yaml`（8 個單位），改為「本效果的回數減少1回」「本效果強度與回數的增減」。


## 6. 還不知道的事

1. **46 個 id 靜態資料沒有**：30 個只存在於語言包、不在狀態 id 清單裡（不是實際的狀態），16 個是舊的狀態 id 但靜態資料沒有（`FavorBuff*ForUI`、`DeliciousSauce` 等）。推定不會出現在詳細框。這版新增的 24 個狀態都已在 11-26 的靜態資料裡分類：`BurningMatch` 是層數＋回數，其餘 23 個（`RougeGreg*`、`Rule*`、`*Joesu`、`SweeperSchema`、`InkwashShadow_*` 等）只有層數。
2. `continuous_turn`（持續時長）：11-26 版遊戲本體的檔案（`resources.assets`、`level0`～`8`、`sharedassets0`～`8`、`globalgamemanagers.assets`）都沒有這個 id。推定在下載的介面 bundle 裡，或根本沒用到。
3. `TypoOnlyBuff`（63 個）會不會出現在詳細框；`VariableBuff`（294 個）執行時的分類是否可能和靜態資料不同。兩者都不可計回數，只影響「層數」或「強度」，推定是層數。
4. **KR 沒寫名稱的數字，各是哪一種數字**：只用遊戲畫面驗證了時間租賃一例，不能當成通則。2026-11-29 用兩個方法查了技能文字：

   **(a) 程式怎麼給狀態**（11-26 版）：
   - 一般的給狀態效果（`CoinAbility_BasicBuff.GiveBuff`）把靜態資料 `buffData.stack`、`turn` 原樣傳給 `GiveBuff_BySkillCoin(目標, 行動, 狀態, stack, turn, activeRound, …)`；`BuffModel.AddBuffStackOrTurn` 把 `stack` 加到第一個數字、`turn` 加到回數，各自以上限截斷。
   - **補 1 的規則**：`CountableBuff.OverWriteForSinBuff`（0x1257FE0，反組譯確認）。只給回數、而目標身上這個狀態的第一個數字是 0 時，第一個數字補成 1；只給第一個數字、回數是 0 時，回數補成 1。例外：充能（`Charge`）在下回合才生效的給法不補；靜態資料 `destroyableOnZero` 為 false 的狀態不補（預設是 true，`BuffStaticData` 建構子）。罪孽類狀態（`SinBuff`）、時間租賃、時間延付都繼承這條，沒有改寫；`CountableBuffNoRefreshTurn` 另有自己的版本。
   - 條件式效果（`CoinAbility_ConditionalBuff`）條件成立時改給 `conditionalData.resultBuffData` 的數字；條件本身的門檻寫在 `conditionBuffData.stack`，但比的是哪一個數字由 `category`（例如 `Buff_Turn`）決定，不能從欄位名稱判斷。
   - 有些效果的數字寫死在程式裡，靜態資料沒有，例如 `GiveParalysisAndVibrationOnSucceedAttackIfUsedVibration` 給震顫 `stack` 2、`turn` 0。

   **(b) 文字逐段對到個別效果**（`method/barenumbers.py`）：技能的 `levelList[k]` 對到同等級的 `skillData`，`desc` 對到技能本身的效果，`coinlist[c]` 對到 `coinList[c]` 的效果，比對「`[X] N 부여／얻음／증가`」：

   | 狀態的分類 | 等於第一個數字 | 等於回數 | 兩者都等於 | 數字不同、只給第一個數字 | 數字不同、只給回數 | 都不等於 | 沒有資料可比 |
   |---|---|---|---|---|---|---|---|
   | 強度＋回數 | 4,168 | **7** | 284 | 30 | 4 | 6 | 67 |
   | 層數＋回數 | 23 | **11** | — | — | — | — | 22 |
   | 只有層數 | 3,138 | — | — | 31 | — | 17 | 300 |

   - 明寫 횟수 的數字有 3,127 處對到回數（只對到第一個數字的 61 處多是「減少」或寫死在程式裡的效果），可見逐段的對應大致正確；「兩者都等於」幾乎都是「`[X] N 부여, [X] 횟수 N 증가`」而效果給 `stack` N、`turn` N，沒寫名稱的那個仍是第一個數字。
   - 「層數＋回數」的 11 處：10 處是已修正的時間租賃、時間延付；另 1 處見下。
   - 「數字不同、只給回數」4 處是 `Skills_personality-02` 同一段裡別的效果，不是候選。
   - 「沒有資料可比」是效果寫在程式裡（被動、特殊硬幣等），要個別看程式。
   - **候選**（KR 沒寫名稱，靜態資料卻給回數；一般給狀態效果，程式照資料給）：

     | 位置 | KR／EN | 靜態資料 | 現行譯文 |
     |---|---|---|---|
     | `Skills_Abnormality-a1c7p1` 837102、`-a1c7p3` 837502 第 2 枚硬幣 | `[Breath] 3 얻음`／`Gain 3 [Breath]` | 自身 `stack` 0、`turn` 3 | 3級 [Breath] 強度 |
     | `Skills_Abnormality-a1c9p3` 134803（禮恩第二階段） | `[WhenUse] [Breath] 1 얻음, 자신의 [Breath] 횟수 1 증가` | 只有一個效果：自身 `stack` 0、`turn` 1（對應後半的 횟수 1；前半的「1 얻음」資料裡沒有） | 1級 [Breath] 強度…1回 |
     | `Skills_Enemy-tkt` 9014302 第 1 枚硬幣 | `[Vibration] 2 부여`／`Inflict 2 [Vibration]` | 目標 `stack` 0、`turn` 2 | 2級 [Vibration] 強度 |
     | `Skills_Abnormality_Refraction6` 956909 第 3 枚硬幣 | `[CondensedBloodRefraction] 2 부여` | 目標 `stack` 0、`turn` 2（同組其他硬幣是 `stack` 1、2） | 2級 … 強度 |
     | `Skills_Abnormality_Mirror7` 136402 | `[Laceration] 2 부여` | `stack` 3、`turn` 2 | 2級 … 強度 |
     | `Skills_Enemy-a1c7p2` 9017601 | `[Laceration] 2 부여, [Laceration] 횟수 3 증가` | `stack` 3、`turn` 2（文字兩個數字寫反） | 2級 強度與3回 |

     這些是官方文字和資料不合，或官方用沒寫名稱的數字表示回數。照資料，前四列實際是「N回」（目標原本沒有時強度補 1）。還沒改譯文，要先在遊戲裡看一處（例如 T 公司的敵人對我方施加震顫後，看我方的震顫是強度 2 還是回數 2、強度 1）。

     **遊戲裡的驗證方法**（2026-11-30）：讓該技能的硬幣命中，點開受影響單位的狀態詳細框，看「強度」（或「層數」）與「回數」各增加多少。技能說明照抄官方文字，不能用來驗證。

     | # | 敵人（技能） | 遇到的地方 | 看誰的狀態 | 照資料 | 照官方文字 |
     |---|---|---|---|---|---|
     | 1 | Cinq協會西部3科 卡米爾（正手直刺）第 2 枚硬幣 | 第 7 章（a1c7p1） | 敵人自己的呼吸法 | 回數 +3 | 強度 +3 |
     | 2 | 發芽的Cinq西部收尾人（嘰咿咿咿）第 2 枚硬幣 | 第 7 章（a1c7p3） | 敵人自己的呼吸法 | 回數 +3 | 強度 +3 |
     | 3 | 食指 父輩 - 禮恩**第二階段**（將刀放平，像割裂呼吸一樣切斷，技能 134803，`/dataList/100`），使用時 | 第 9 章（a1c9p3） | 敵人自己的呼吸法 | 只有回數 +1 | 強度 +1、回數 +1 |
     | 4 | T公司 3級徵收人員 - 槍殺（T公司製加速切割機）第 1 枚硬幣 | T 公司活動（tkt）、鏡像迷宮 4 | 被命中的我方人格的震顫 | 回數 +2 | 強度 +2 |
     | 5 | 折射的應龍（龍淚成濤）第 3 枚硬幣 | 折射軌道 6 | 被命中的我方人格的龍血 | 回數 +2 | 層數 +2 |
     | 6a | 電擊蜈蚣（蠕動的尾） | 鏡像迷宮 7 | 被命中的我方人格的流血 | 強度 +3、回數 +2 | 強度 +2 |
     | 6b | 快樂的遊行血魔（歡迎來到夢幻的慶典！） | 第 7 章（a1c7p2）、折射軌道 5、鏡像迷宮 5 | 被命中的我方人格的流血 | 強度 +3、回數 +2 | 強度 +2、回數 +3 |

     - 目標原本最好沒有這個狀態：補 1 的規則會讓兩種結果一眼分開（例如第 4 處，照資料是「強度 1、回數 2」，照官方文字是「強度 2、回數 1」）。原本就有時，比命中前後的增加量。
     - 在同一次拚點結束、回合結束前就看：呼吸法暴擊時消耗回數，流血、震顫在觸發或回合結束時也會變動。
     - 確認同一回合沒有別的來源也給同一個狀態（同技能的其他硬幣、敵人的被動、我方的 E.G.O 飾品）。第 4 處同一枚硬幣另有「自身震顫回數 +2」，那是給敵人自己，不影響我方。
     - 第 3 處要看第二階段：第一階段（1347）有同名技能 134703（`/dataList/89`），原文只寫「[Breath] 횟수 1 증가」，資料也只給回數 1，和原文一致，不是候選。第二階段（1348）的原文是「[Breath] 1 얻음, 자신의 [Breath] 횟수 1 증가」，資料仍只有一個效果（回數 1）。所以第 3 處不是「沒寫名稱的數字是回數」，而是官方文字多寫了資料沒有的「強度 +1」（`barenumbers.py` 把沒寫名稱的 1 配到了同一段的回數效果）；第二階段若只見回數 +1、強度不變，就是資料正確。2026-11-30 使用者截圖：第一階段「強度 7、回數 2 → 強度 7、回數 3」（回數 +1，和原文、資料一致）；第二階段在拚點階段使用時「強度 39、回數 13 → 強度 39、回數 15」。第二階段一定帶著狀態「心 - 禮恩」（`Shin_Rien`：被動 134801 換階段時「[Shin_Rien]이 없으면 즉시 얻음」），它的靜態資料有 `GiveBuffStackAdderIfNotZero`（呼吸法 `stack` +1）與 `GiveBuffTurnAdderIfNotZero`（`turn` +1），各自只在技能原本有給那個數字時才加。照資料：使用時回數 +1、強度 0，加成後回數 +2、強度不變，和截圖完全一致；若官方文字的「[Breath] 1 얻음」真的給了強度 1，加成後強度應為 41。結論：資料正確，第二階段官方文字的「強度 +1」實際上沒有發生。第一階段回數只 +1，是因為那時還沒拿到「心 - 禮恩」（第一階段要先用過強力技能，攻擊結束時才獲得，被動 134702）。譯文照官方文字，不改（使用者決定）。
     - 第 1～3 處是敵人給自己的呼吸法：點敵人看它的狀態，在那枚硬幣命中後（第 3 處是用完那個技能後）馬上看。
     - 驗證一處就能判斷「這類沒寫名稱的數字其實是回數」是否成立，再決定其他幾處。狀態加在我方身上的第 4、5 處最容易看。截圖時記下第幾回合、目標原本有沒有這個狀態。
   - 已排除：`Skills_Enemy-tkt` 9014402「`[Vibration] 2 부여`」由寫死的程式給 `stack` 2；`Skills_Abnormality-a1c7p3` 837602「5 이상이면, 대신하여 [Burst] 2 부여」給的是 `resultBuffData` 的 `stack` 2。兩處都是強度，現行譯文正確。
   - 沒查到的：被動、E.G.O 被動、飾品、恐慌等文字（效果多半寫在程式裡），以及上表「沒有資料可比」的部分。

## 7. 重做的方法

- 分類：`method/buffquantities.py`（讀靜態資料包解出的 JSON 與語言包，輸出 [data/buff-quantities.tsv](data/buff-quantities.tsv)）。拿到新版靜態資料包後先用 `staticdata.py unpack` 解開再跑。`CountableBuff` 的子類別清單寫在腳本裡，遊戲改版後要照型別宣告重新核對。
- 文字對照的完整衝突清單（176 處，含官方三語與譯文）沒有放進版控，用同一支腳本的 `conflicts` 指令重產。
- KR 沒寫名稱的數字和靜態資料的比對（第 6 節第 4 項）：`method/barenumbers.py`。程式的部分（補 1 的規則等）列在 `method/watch.json`，遊戲改版後用 `fingerprint.py` 比對。
- 數字和靜態資料的逐處核對：同一支腳本的 `check` 指令（`check <靜態資料 JSON> <raw> <譯文> <狀態 id,…>`）。它比對技能文字裡「N級／N層 [X]」與 `buffData.stack`（或 `value`）、「N回 [X]」與 `buffData.turn`；被動、恐慌、飾品等沒有 `buffData` 的文字只列出來，要人看原文判斷。2026-11-29 對 19 個「層數＋回數」狀態跑出的不符正好是第 5 節那 15 處。
