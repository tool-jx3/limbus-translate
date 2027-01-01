# 新模式「圖式構築」（Schemacraft）

2026-11-28。依據是 2026-11-26 版的 `GameAssembly.dll`、`global-metadata.dat`、靜態資料包、`resources.assets` 與 `globalgamemanagers.assets`，`raw-20261126` 的語言包，以及 `tw` 的 `raw-20261126` 建置（`75150b17`）。位址都是 11-26 版的 RVA。

「確認」＝反組譯、反編譯結果與呼叫關係或資料裡直接讀到；「推定」＝有依據但沒有直接讀到。

## 先講結論

- 模式的名稱是 도상구축／Schemacraft／スキーマ構築，譯文「圖式構築」（詞彙表已收）。程式裡的 Limtochess、SchemaCraft 只是內部名稱，語言包沒有任何地方寫「림토체스」。
- 屬於這個模式的文字檔有兩個：`LimtochessUI`（1,025 筆）與 `SchemaCraftChoice`（63 筆），都是一般介面文字表（`ui`），欄位只有 `content`。`-schema` 結尾的 6 個檔是這個模式的敵人，放在一般的敵人、技能、被動、狀態、關鍵字、恐慌表裡，照既有規則顯示。`_Synergy` 與 `SynergyKeyword` 不屬於這個模式（第 1 節）。
- **這個模式的介面文字不做關鍵字連結**：`[재개]`、`[{0}]` 這類方括號照原樣顯示，`(과/와)` 也不會被處理（第 2 節）。
- **文字空白或錯誤時會變成韓文**：程式為約 60 個 id 準備了寫死的韓文備用句；譯文空白、等於 id、`{n}` 超出範圍時就顯示韓文（第 2 節）。
- **有一段韓文是程式寫死、語言包翻不到的**：事件選項的代價框會用「 또는 」（或）把兩行苦難文字接起來。另一段寫死的「적 체력 +N%…」依這一版的設定不會出現（第 2 節）。
- 這一版有幾項功能被設定關掉（協同效果一行、菁英房轉換等），對應的文字目前看不到，但仍要翻（第 4 節）。**12-31 版已打開協同效果一行與略過的懲罰**（[15](15-2026-12-31.md) 第 2 節）。
- 現行譯文全部是本專案翻的（另有少量人工調整與數字複本），沒有暫用英文或韓文的單位；但**同一個詞有好幾種譯法**，也有和其他檔或詞彙表衝突的譯名（第 5 節）。
- `LimtochessUI` 目前歸 `ui` 族群，但其中約 250 句是戰鬥效果文字，沒有帶到戰鬥文字的指引（第 6 節）。

## 1. 文字檔與讀取方式

官方檔案清單（`RemoteLocalizeFileList.json`）的對應（確認）：

| 檔案 | 筆數 | 表 | 讀取 | 顯示的欄位 |
|---|---|---|---|---|
| `LimtochessUI` | 1,025 | `ui` | `LimtoUIText.Get` 0x2FA5960；`LimtoEventLogic.Text` 0x2F11480／`TextOr` 0x2F114A0；部位卡標題直接讀；prefab 上的靜態標籤（推定） | `content` |
| `SchemaCraftChoice` | 63 | `ui` | 只有 `LimtoEventLogic.ChoiceText` 0x2F10370（執行時組 id） | `content` |
| `Enemies-schema`、`Skills_Enemy-schema`、`Passives_Enemy-schema` | 1、13、11 | 敵人、技能、被動 | 一般戰鬥介面 | 同 [07](07-field-display.md) |
| `Bufs-schema`、`BattleKeywords-schema`、`PanicInfo-schema` | 7、7、1 | 狀態、關鍵字、恐慌 | 一般戰鬥介面 | 同 [07](07-field-display.md)、[03](03-keywords.md) |
| `Bufs_Synergy`、`BattleKeywords_Synergy` | 1、1 | 狀態、關鍵字 | 一般戰鬥介面 | 同 `Bufs`、`BattleKeywords` |
| `SynergyKeyword` | 2 | **新表** `synergyKeyword`（`TextData_SynergyKeyword`，欄位 `name`） | 單位資訊的協同效果框 `UnitInformationSynergyBox`（12-31 版查到，[15](15-2026-12-31.md) 第 3 節） | `name` |

- `-schema` 檔的內容是這個模式的頭目：黑雲會副會長俊（6002）、電線桿與巷弄惡犬（6011）、清道夫等。
- `_Synergy`、`SynergyKeyword` 是一般戰鬥的「協同效果」，給新人格「第 4 根火柴」系列用，和這個模式無關。
- JP 另有 `LimtochessUI-nextupdate`、`SchemaCraftChoice-nextupdate`，不在官方清單裡，不會載入，內容也是韓文暫時文字；流程只依 KR 的檔案，不必處理。

**`LimtochessUI` 的 id 與畫面**：1,025 個 id 有 695 個直接寫在程式裡，其餘約 330 個是執行時用前綴加數字或代碼組成（`briefing_threat_N`、`defense_preset_name_N`、`event_boss_name_<key>`、`synergy_set_*`、`elite_fx_*`、`defense_identity_condition_<人格 id>`、`part_focus_6011_*` 等），或是 prefab 上的靜態標籤（推定）。前綴與畫面的對應：

| 前綴 | 畫面 |
|---|---|
| `entrance_*`、`mode_*`、`lobby_*`、`beta_*` | 從大廳進入的視窗、橫幅 |
| `pass_*`、`ink_pass_*` | 圖式構築通行證（獎勵、成就） |
| `start_*` | 起始隊伍（手動或自動編隊、每日刷新） |
| `map_*`、`roll_*`、`room_type_*`、`hud_*` | 地圖（擲骰盤）、設定選單、上方資訊列 |
| `roominfo_*` | 表象（地圖格）的資訊面板 |
| `battleprep_*`、`briefing_*`、`defense_*` | 戰前三步驟：隊伍 → 防守策略 → 簡報 |
| `battle_*`、`gauge_*`、`egobar_*`、`unitstatus_*`、`band_*`、`option_*` | 自動戰鬥的介面：速度與暫停、行動量表、E.G.O 列、重試與放棄 |
| `report_*` | 每場戰鬥的報告 |
| `packselect_*`、`pack_*`、`packpreview_*`、`roster_*` | 戰後開卡包、選人格與 E.G.O、隊伍超過上限 |
| `elite_*`、`elite_fx_*` | 菁英獎勵、菁英房的強化效果 |
| `rest_*`、`tempt_*`、`bossreward_*` | 休息、誘惑、圖式通關獎勵 |
| `event_*`（＋`SchemaCraftChoice`） | 事件房 |
| `synergy_*` | 卡片下方的協同效果一行 |
| `final_*`、`completion_*`、`weekly_*` | 整局結算 |
| `notice_*`、`confirm_*` | 提示訊息、確認視窗 |
| `sweeper_*`、`part_focus_*` | 清道夫頭目戰的計時橫幅、部位卡（「優先攻擊電線桿」） |

程式用到、KR 卻沒有的 id 有 7 個（`limtochess_final_battle_detail` 等）和 `limtochess_mission_category_title_*`，會顯示 `Unknown` 或韓文備用句；JP 的 nextupdate 已有其中 3 個，推定下次更新才補上。

**`SchemaCraftChoice` 的 id**（確認）：`"schemacraft_choice_" + 事件編號 + "_" + 後綴`。

| 後綴 | 顯示在 |
|---|---|
| `title` | 事件房的標題（靜態資料沒給標題時才用） |
| `text` | 事件房的內文（同上） |
| `option_<代號>` | 選項的標題 |
| `option_<代號>_desc` | 選項的說明 |
| `skip` | 「略過」選項的標題 |

- 選項的效果與代價兩個框來自 `LimtochessUI`（`event_effect_*` 加換行加 `event_reroll_left`；`event_penalty_*`、`event_hardship_*`）。
- 選項代號來自靜態資料，**不一定連續**（202 有 `option_a`、`option_c`，沒有 `b`），不要「補齊」。
- **事件 203 在 KR 是空的**，遊戲因此改顯示 `limtochess_event_boss_title`「BOSS 選項 {0}」等備用文字；譯文保持空白是對的。
- 內文用第二人稱（당신 → 你），JP 的敘述者是女性口吻。

## 2. 程式組出來的字

**韓文備用句**（`LimtoEventLogic.TextOr` 0x2F114A0，確認）：

- 文字是 null、空字串、等於 id、或是 `Unknown` 時，顯示程式寫死的韓文；有參數時，`{n}` 超出範圍導致格式化失敗也一樣。約 60 個 id 走這條路（`hud_*`、`event_deck_*`、`event_boss_*`、`event_reroll_left`、`battle_stage`、`battle_turn` 等）。其中有些備用句是舊的寫法（「도상 패널티」，KR 檔已改成「도상 왜곡」）。
- 直接用 `LimtoUIText.Get` 讀的 id 沒有備用句：沒有文字就顯示 `Unknown`；`{n}` 超出範圍推定會讓那段程式出錯（[04](04-other.md)）。
- 所以：**KR 有文字的單位不能留空、不能寫成 id；`{n}` 的種類與編號要和 KR 完全相同**。KR 本來就空的（事件 203、`packselect_discard`、`start_desc_topcost`）保持空白。

**程式傳了、KR 卻沒用的參數**（確認）：保持 KR 的編號，不要重新編號，也不要照 EN。

| id | 傳入參數 | KR 用到 |
|---|---|---|
| `limtochess_battle_retry_count` | 3 個 | `{0}`、`{2}`（`report_retry_button`、`battle_retry_confirm_desc`、`battle_giveup_confirm_desc` 只用 `{2}`） |
| `limtochess_tempt_roll_cost` | 2 個 | 只有 `{1}`（`{0}` 是欄位代號） |
| `limtochess_tempt_roll_free`、`battle_retry_used_up`、`packselect_rest_desc`、`packselect_discard` | 1～2 個 | 都沒用 |

**EN 的佔位符有錯**，不能拿 EN 當依據：`final_count`（KR「{0}…/{1}」、EN「/1」）、`packselect_confirm_count`（EN 多了 `%`）、`final_damage_row`（KR 用 `{4}`、EN 用 `{0}`）、`event_hardship_stacked`（EN 把 `{1}` 寫成 1）。

**程式加上的分隔與格式**（確認）：

| 位置 | 程式做的事 | 對翻譯的意義 |
|---|---|---|
| 人格名稱（`LimtoDisplayNames.Personality` 0x3125400） | `limtochess_personality_name`「{0} {1}」：`{0}` 是 `Personalities` 的稱號（換行改成空格），`{1}` 是 **`Characters` 的罪人名字**，不是人格自己的名稱 | 這個模式裡的人格名稱一律是「稱號 罪人名」；改這一句會改到整個模式的人格名稱 |
| 卡包關鍵字 | 用 `BattleKeywords` 的 `name` | 「[ {0} ] 卡包」裡是關鍵字名稱 |
| 所屬 | 用 `UnitKeyword_<代碼>`（一般的所屬篩選文字） | — |
| 協同效果一行（`LimtoSynergyText`） | 項目用「 · 」相接，超過時加「+{0}」，整行包在 `<size=13>` 裡 | 字級 13，要短 |
| 菁英效果（`LimtoEliteEffectText`） | 標題 ＝ `room_info_elite_fx`＋「 — 」＋名稱以「 · 」相接；說明 ＝「名稱: 說明」逐行 | 名稱前後不要再加冒號或破折號 |
| 苦難、圖式扭曲的數字（`LimtoHardshipHudText`） | 數字已帶正負號（`+0.#;-0.#`），多個值以「 · 」相接 | 範本裡不要再加「+」 |
| 事件選項的效果框 | 效果＋換行＋剩餘重擲次數 | — |

**語言包翻不到的韓文**（字串確認，是否出現依這一版的靜態資料判斷）：

- **會出現：「 또는 」**。事件房選項的代價框，在伺服器給的選項資料沒有苦難文字時，由 `LimtoEventLogic.OptionHardshipText` 0x2F11150（與 `PreviewHardshipText` 0x2F0EE20）把兩行翻好的苦難文字用寫死的「 또는 」直接接起來，例如「所有敵人的體力 +10% 또는 所有敵人造成的傷害量 +20%」。伺服器的資料多常沒有苦難文字，沒有查到。表象資訊面板呈現同樣的資訊時用的是語言包的 `limtochess_roominfo_effect_hardship`「{0} 또는 {1}」，那一處翻得到。
- **不會出現：「적 체력 ±N% · 적 피해 ±N% · 적 공격 레벨 ±N · 적 방어 레벨 ±N」與「효과 없음」**（`DescribeEffect` 0x2F0F5F0）。呼叫它的地方都只在苦難模式是 `FourAxis` 時才走，這一版的設定是 `TwoAxis`（`schema-craft-dials.json` 的 `LimtoEventDials.HardshipModel`），選項也都沒有個別的苦難數值。
- 目錄資料缺項時，程式顯示「인격{0}」「에고{0}」「기프트{0}」（`LimtoCatalog`）；卡包「L사」（L公司）找不到對應的所屬 id，推定在每種語言都顯示韓文「L사」。
- 程式畫的 `*Screen` 介面（`LimtoPackScreen`、`LimtoMapScreen` 等）有約 70 段韓文片段，推定是除錯或原型用、正式版不顯示，沒有證實。
- `LimtoOnlineRun.DescribeError` 有 52 句韓文伺服器錯誤訊息，會不會出現在提示裡不知道。

**其他**：

- `<size=13>` 是程式唯一設定的字級；其餘文字框的寬度與自動縮字要讀介面的 prefab 才知道。
- KR 的 `\n` 是刻意的（兩行的卡片說明），`<color=#…>` 也寫在 KR 文字裡，都照 KR。
- 這個模式的介面文字不經關鍵字處理（`TMProStringMatcher` 在這個模式只用在 E.G.O 飾品說明）。所以 `[ID]` 不會變成名稱，**文字裡提到狀態時要手寫與 `Bufs` 相同的名稱**（第 4 節）。

## 3. 模式的概念與用語

（依程式與資料整理；括號裡是現行譯文。）

- **結構**：一局（판，局）由幾個**圖式**（도상，「第 {0} 圖式」）組成。每個圖式是一張擲骰前進的地圖，格子叫**表象**（표상）。移動用**擲骰**（굴림）與**額外擲骰**（추가 굴림）；**超額擲骰**（초과 굴림）會累積**圖式扭曲**（도상 왜곡：敵人等級、拚點威力、最終威力、傷害、體力上限提高），第 3 次起剩下的一般戰鬥變成菁英戰。
- **房間**：起點、常規（일반）、菁英（정예）、休息（휴식）、誘惑（유혹）、事件（이벤트）、BOSS（보스）、最終 BOSS、空房。
- **隊伍**：人格有**經費**（코스트，`COST {0}` 保留英文）、這個模式專用的**同步**（동기화 N단계，用人格**碎片**（조각）或**通用碎片**（범용 조각）提升）、等級，E.G.O 有**異想解析**階段。起始隊伍可手動或**自動編隊**（자동 편성），每天有**刷新**次數。**構築力**（구축력）是隊伍強度，和建議值比較（주의／적정／여유）。
- **獎勵**：戰後開**卡包**（팩），內有人格與 E.G.O 卡，分 N 級；菁英獎勵是人格替換、招募、成長；圖式通關獎勵、休息、誘惑各有不同選項。
- **事件**（`SchemaCraftChoice`）：選項的代價是**苦難**（고난，EN「Obstacle」：之後所有敵人的體力、傷害、攻擊或防禦等級累加）或**懲罰**（패널티：SP、碎片、體力、攻擊等級、拚點威力）。BOSS 事件決定最終 BOSS：俊、里卡多、都市的清道夫、巷弄惡犬與四腳、黑雲會。
- **菁英效果**（정예 효과）：菁英房敵人的 13 種強化（싸움꾼、발놀림、연장、선제공격、맷집、발버둥、두목、막싸움、의리、이자、길동무、위압、뒷배）。
- **戰鬥**：自動進行的準即時戰鬥。每個單位依自己的**個人回合**（개인 라운드）行動，另有**共同週期／共同回合**（공통 주기／공통 턴）；戰前選**防守策略**（預設與每個人格的條件）；**E.G.O 列**把 E.G.O 拖到敵人身上（共鳴、完全共鳴）；可以**再次挑戰**；戰後有報告。
- **部位卡**：告訴玩家要先打哪個部位的警告卡，例如 6011「優先攻擊電線桿」，以及「已破壞」「失敗」「赤雷即將發動」。
- **協同**（시너지）：人格或 E.G.O 的組合（`synergy_set_*`），依隊伍中的人數分弱、中、強。和一般戰鬥的「協同效果」（`SynergyKeyword`、`_Synergy`）是不同的東西。
- **通行證**（도상구축 패스）：每週經驗上限 1,000，有成就（업적）。
- `ink_*` 是介面的水墨風外觀，不是遊戲用語；`ink_gauge_*`、`ink_band_*` 和 `gauge_*`、`band_*` 是同樣的文字。

## 4. 靜態資料與介面檔確認的事

**事件**（`schema-craft.json` 的 `eventList`，確認）：

| 事件 | 種類 | 選項 |
|---|---|---|
| 1～8 | 一般事件（`deck`） | A、B（事件 8 有 C），另加程式補上的「略過」 |
| 201 | BOSS 事件 | a 都市的清道夫、b 里卡多、c 巷弄惡犬、d 開放第 2 階段、e 放棄 |
| 202 | BOSS 事件 | a 黑雲會、c 放棄（沒有 b） |
| 203 | BOSS 事件 | a LERUSE；目前沒有任何選項會開放它，進不去 |

- 沒有事件或選項用自己的文字 id，全部來自 `schemacraft_choice_*`。資料會用到的 id 在 KR 都有，KR 的 id 也都有用到。
- 一般事件沒有 `option_*_desc`：遊戲照樣去讀、拿到空字串、說明框留空。不要補這些 id。
- 「略過」只加在一般事件（1～8），和 KR 相同。
- 苦難數值依等級 1～5：體力 +5／7.5／10／12.5／15%、傷害 +10／15／20／25／30%，用「0.#」格式，所以會有「+7.5%」。範本 `limtochess_event_hardship_hp`／`_dmg` 自己已經有 `+` 與 `%`。
- 最終 BOSS 的名稱與弱點 id 由代碼組成（`event_boss_name_<代碼>`）；KR 有 jun、ricardo、cleaners、alley、blackcloud，**沒有 leruse**。事件 203 進得去時會直接顯示「LERUSE」，目前進不去。

**菁英效果**：13 種全部使用 `limtochess_elite_fx_<id>`（名稱）與 `_desc`（說明），26 個 id KR 都有、沒有多餘。數值依圖式（第 1～5 圖式）代入 `{0}`、`{1}`，KR 文字裡自己寫的數字（例如「50%」）和資料相符。

**協同效果**：46 個組合名稱與 KR 的 `synergy_set_*` 完全對應。組合名稱是成員人格稱號的共同部分，所以要和那些人格的稱號一致（第 5 節）。**這一版把協同效果一行關掉了**（`SynergyTags = false`），54 句 `synergy_*` 目前都不顯示；只是設定，之後可能打開，仍要翻。12-31 版的設定已改成 `true`（[15](15-2026-12-31.md) 第 2 節）。

**部位卡**：兩條規則。6011（巷弄惡犬的電線桿）用 `limtochess_part_focus_6011_pole`，計數狀態是 `ElectricPolePower`；6002（美音）的文字 id 是空的。結果文字 `_broken`、`_failed`、`_imminent` 資料與程式裡都找不到字面，推定是程式在 id 後面接上的。

**防守條件**：92 筆，正好對應 KR 的 92 個 `defense_identity_condition_<人格 id>`。

**敵人名稱**：這個模式的敵人大多沿用舊檔的名稱（巷弄惡犬、四腳、里卡多、都市的清道夫 A～D、黑雲會 副會長 俊），只有 6002 美音用 `Enemies-schema`。戰前簡報顯示的就是這些名稱，所以 `LimtochessUI` 裡的 BOSS 名稱要和它們一致。

**跨檔的依賴**：入口鎖定的條件文字借用 `MirrorDungeonUI_8` 的 `mirrordungeon_theme_pack_blocked_short_110`（「通關9.5-26與第十章」），推定代入 `limtochess_entrance_locked`「{0}後可進入」。那一句要維持「條件」的寫法。

**這一版關掉的功能**（11-26 版；設定值確認，影響推定；12-31 版協同效果一行與略過的懲罰已打開，見 [15](15-2026-12-31.md) 第 2 節）：協同效果一行；表象的 SP 獎勵（`BonusEnabled = false`）；超額擲骰轉菁英戰（`EliteConversionOverRoll = 0`，但 `map_elite_conversion_warning` 仍說「第 3 次起」）；休息的 SP 選項；略過的懲罰（`PenaltyEnabled = false`，資訊面板仍列出）；E.G.O 飾品相關（`EgoGiftsEnabled = false`）。圖式扭曲目前只有「敵人等級」一種。對應的文字目前大多看不到。

**KR 文字裡寫死的數字**和目前的設定一致（碎片 2/3/3、通用碎片 4/6/6、同步上限 3、+40%、每週 1,000、重試 2 次）。設定一改，所有語言的這些句子都會過時。

**遊戲本體裡的介面**（`resources.assets` 的靜態標籤，用 11-26 版的 `globalgamemanagers.assets` 讀）：只有隊伍編成畫面在本體裡（`Prefab_DungeonFormationUIPanel_Limtochess`、`PrepFormationPanel`，118 個文字元件）。綁的文字 id 大多是一般編成畫面共用的（`MainUIText`、`FormationUI_S6`、`RailwayDungeonUI_4`／`_5`、`BattleUIText`，例如「選擇人格參戰」「所有人格」「無法出戰」「固定編隊」），改它們也會改到這個模式；`LimtochessUI` 自己的只有 `limtochess_cost_tag`（COST，框寬 70）與 `limtochess_battleprep_back`（返回，框寬 391）。其餘畫面在下載的 bundle 裡。

## 5. 現行譯文

**誰翻的**（`tw` 的紀錄，確認）：

| 檔案 | 本專案新譯 | 複本 | 人工調整 | Paratranz |
|---|---|---|---|---|
| `LimtochessUI` | 978 | 47（只有數字或佔位符） | 0 | 0 |
| `SchemaCraftChoice` | 51 | 4（事件 203 的空白） | 8 | 0 |
| `Skills_Enemy-schema` | 32 | 23 | 0 | 38（沿用舊的技能名稱） |
| `Passives_Enemy-schema` | 28 | 0 | 0 | 2 |
| 其他 `-schema`、`_Synergy`、`SynergyKeyword` | 全部 | 部分 | 0 | 0 |

**同一個 KR 有好幾種譯法**（`LimtochessUI` 內；數字是整個檔裡含該譯法的句數，「同步」那一列是出現次數）：

| KR | 現行譯文 | 備註 |
|---|---|---|
| 동기화 N단계 | 同步N階段 36／同步N階 34 | 同一組 id 內也不一致（`elite_personality_sync`「同步{1}階段」、`elite_sync`「同步{0}階」） |
| 편성 | 編隊 56／編成 14／編入 9 | 詞彙表只收了「자동 편성 → 自動編隊」 |
| 교체 | 替換 31／交換 6／更換 4 | |
| 새로고침 기회 | 刷新機會 15／刷新次數 7 | KR 每處都同一個詞 |
| 최대 체력 | 最大體力 8／體力上限 1 | 審核 #30 的改寫只改了單獨成句的那一處，同一組懲罰文字現在不一致 |
| 수비 (스킬) 사용 | 使用防守 92／守備技能 3 | 詞彙表是「수비 스킬 → 守備技能」 |
| 아군 | 友方 17／我方 11 | 報告畫面用「我方」 |
| 이어하기（按鈕） | 按鈕是「繼續遊戲」，兩處提到它的文字寫「繼續」 | 按鈕與說明不一致 |

**和其他檔或詞彙表衝突**（2026-11-28 已修正下表與下一張表的全部單位，寫成人工調整 `rules/adjustments/2026-11-28-schemacraft-terms.yaml`，共 14 個單位；另在詞彙表加上有空格的「골목 파수견 → 巷弄惡犬」；兩處提到「이어하기」按鈕的文字也改成「繼續遊戲」）：

| KR | 這個模式的譯文 | 其他地方 | 原因 |
|---|---|---|---|
| 골목 파수견·포레그 | 後巷看門犬．四腳 | 戰前簡報顯示的敵人名稱、被動與詞彙表是「巷弄惡犬」「四腳」，應寫「巷弄惡犬．四腳」 | 詞彙表條目寫成「골목파수견」（沒有空格），比對不到這裡的「골목 파수견」 |
| 적뢰 | 赤雷 | `Skills_Enemy-schema` 的技能名稱「赤色閃電」（5 處） | |
| 약지（協同組合） | 環指 1 處／無名指 2 處（「蜘蛛巢 無名指」「無名指 野獸派」） | 所屬名稱與成員人格的稱號都是「環指」（蜘蛛巢 環指 父輩、環指 野獸派 導覽員） | 組合名稱是成員稱號的共同部分 |
| 료.고.파 | R.B. | 所屬名稱與成員稱號是「良．派」（良．派 幫廚、廚師長） | 同上 |
| 흑수 - 오 필두 | 黑獸-午 筆頭 | 成員稱號是「黑獸 - 午 筆頭」 | 只差空格 |

**手寫的狀態名稱和 `Bufs` 不同**（`defense_identity_condition_*` 的防守條件不做關鍵字處理，名稱要手寫一致；另有 98 個相符）：

| KR | 這個模式的譯文 | `Bufs` 的名稱 |
|---|---|---|
| 사완 | 巳腕 | 巳臂 |
| 혈찬 | 血餐 | 血宴 |
| 램프 | 燈 | 目燈 |
| 적안 | 赤眼 | 赤瞳 |

**還沒動、要先決定寫法的**：上面「同一個 KR 有好幾種譯法」那張表（包括「最大體力／體力上限」：審核 #30 只改了單獨成句的一處，整組要用哪個還沒決定）。其他可以考慮的：「임전 → 未雨綢繆」語意偏離（KR 是「臨戰」）；「주사위 굴림 → 骰子擲骰」不順；「시너지」在這個模式寫「協同」、一般戰鬥寫「協同效果」，要不要統一待定；13 個菁英效果名稱是新詞，可以收進詞彙表。

## 6. 族群

| 檔案 | 現在的族群 | 合適嗎 |
|---|---|---|
| `LimtochessUI` | `ui`（`*UI`） | **部分**：約 250 句是戰鬥效果文字（`elite_fx_*_desc`、`event_penalty_*`、`roll_penalty_*`、`defense_identity_condition_*`，有狀態名稱、層數與強度、「傷害增加」「攻擊等級降低」「不低於 N」），但 `ui` 沒有帶 `guides/shared/battle-text.md`。可以在 `guides/routing.yaml` 的 `guides:` 加一條 `when: "LimtochessUI"` → `guides/shared/battle-text.md` |
| `SchemaCraftChoice` | `mirror` | 可以（性質接近 `ActionEvents`），但它帶的戰鬥與技能文字指引用不到，第二人稱敘述更需要 `guides/shared/phrasing.md`；可以加一條 `guides:` |
| `-schema` 6 個檔 | `enemy`、`keywords` | 合適 |
| `_Synergy`、`SynergyKeyword` | `keywords` | 合適 |

## 7. 還不知道的事

1. 事件選項的代價框多常走寫死「 또는 」的那條路（取決於伺服器給的選項資料），要在遊戲裡看。
2. 下載的介面 bundle（`UI/LIMTOCHESS_ENTRANCE.prefab`、`Limtochess/UI/PanelRegistry` 等）：其餘畫面的文字框寬度與縮字、程式畫的 `*Screen` 介面是否在正式版出現、E.G.O 飾品相關文字是否真的隱藏。
3. （2027-01-01 已查到：`SynergyKeyword` 由單位資訊的協同效果框讀；`LimtoOnlineRun.DescribeError` 的韓文只寫進記錄檔，不會出現在畫面上。見 [15](15-2026-12-31.md)。）KR 還沒有的 7 個 id、`mission_category_title_*`、通行證經驗道具 20051 的名稱何時補上。
