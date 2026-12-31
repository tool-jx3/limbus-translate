# limbus-translate

為《Limbus Company》建立臺灣繁體中文（zh-TW）語言包：每次遊戲更新後，取得官方原文（KR 為主，JP、EN 輔助），使用 Claude Code 翻譯，產出可安裝的語言包並發布成 GitHub Release。

授權：程式碼為 GPL-3.0（見 `LICENSE`）；`guides/`、`glossary/`、`rules/` 與 `tw` 分支的譯文為 CC BY-NC-SA 4.0（見 `LICENSE-CONTENT`）。遊戲原文的著作權屬 Project Moon；語言包內的字型 Sarasa Gothic 為 SIL OFL。

## 安裝語言包

1. 到本 repo 的 Releases，下載最新的 zip。兩種擇一：`zh-TW_text_*.zip` 只有文字；`zh-TW_complete_*.zip` 另含字型。
2. 把 zip 內的 `LimbusCompany_Data/` 解壓到遊戲資料夾。
3. 在遊戲設定選擇 zh-TW。

## 運作方式

| 分支 | 內容 | 誰寫入 |
|---|---|---|
| `main` | 程式、翻譯規則（`guides/`、`glossary/`、`rules/`）、workflow | 人 |
| `raw` | 每次遊戲更新的官方原文快照，一次更新一個 commit 與 tag（`raw-YYYYMMDD`）：`kr/`、`en/`、`jp/` 三個語言包，以及 `common/`（不分語言的檔：官方檔案清單、語音表、RPG 檔案清單） | 只有 CI |
| `tw` | 每個單位的譯文紀錄、待譯清單、報表、每個 Release 的比對紀錄（`.meta/history/<tag>.json`）與建置出來的語言包 | 只有 CI |

Release（`zh-TW-YYYYMMDD.N`）也只由 CI 建立，而且只在語言包的內容和上一個 Release 不同時才建立（見「GitHub Actions 設定」）。人要改什麼，都經由 `main`（見「人工介入」）。CI 對 `main` 不直接 push，只開規則 PR 讓人審核（見「收到規則 PR 怎麼處理」）。

## 網站

譯文對照網站：https://tool-jx3.github.io/limbus-translate/

網站把每個檔案的 KR、JP、EN 原文與 TW 譯文並排顯示（表格與劇本兩種模式），標出每句譯文的來源並可依來源篩選，也能全文搜尋（子字串或正規表示式）。勾選頁首的「顯示原始標籤」時，全文搜尋比對含標籤的原文（rubycustomize 也照紀錄的寫法 `<rubycustomize=讀音>本文</rubycustomize>`），例如搜尋 `rubycustomize` 就列出用到它的所有位置。資料只放最新一次建置，由 CI 產生並部署，不 commit 到任何分支。網站用每頁的 `<meta name="robots" content="noindex, nofollow">` 要求搜尋引擎不收錄。`site/public/robots.txt`（`Disallow: /`）也會一起部署，但網站是專案網站（網址帶 `/limbus-translate/`），爬蟲只讀主機根目錄的 `robots.txt`，所以這個檔案在這個網址上不起作用，有效的是 `<meta>`；只有改放在自訂網域的根目錄時它才會被讀到。網站不收集使用者資料，也不使用外部 CDN。

檔案的先後（目錄裡同一層的檔、「上一個／下一個檔」、更新頁）：先照類別（`guides/routing.yaml` 的 `priority`），同一類別裡劇情檔照遊戲的順序（`rules/story-order.yaml`：同一個節點戰前 `B` → 戰鬥中 `I` → 戰後 `A`，迷宮接在該章之後），表上沒有的檔排在後面、照檔名。目錄裡 `StoryData/` 也照這張表的組來分：「主線」「插曲與活動」「人格故事」底下一章、一個活動或一個角色一組，組名取自譯文裡的章節與活動標題。這張表是從遊戲的靜態資料產生的，不要手改；遊戲新增章節或活動後照 `docs/research/2026-11-15-game-text-logic/method/README.md` 的「劇情檔的順序」重新產生，`lct rules lint` 會對表上有、KR 沒有的檔提出警告。

網站另有「審核」頁（`#/r/<suggestions|warnings|notes|todo|scope>`），把人需要看的項目集中成五個分頁（四個加上「詞彙範圍」），網頁唯讀：

- 五個分頁：規則建議、檢查警告、譯者註記、待辦、詞彙範圍（說明見下一項）。待辦與審核 Issue 的項目相同，只放規則建議分頁沒有的種類。
- 檢查警告分頁：同一個詞彙表詞條漏譯的 `term-missing` 警告合成一張「詞彙群組」卡，不再一句一張。標題為「詞彙表：<KR> → <譯名>（<未確認> 處）」；有單位已確認時才加「，<M> 處已確認」，卡片列出該詞條在每個單位的原文與譯文。
- 詞彙群組的 ID：複製群組卡得到 `termgroup/<KR 雜湊>/<譯名雜湊>@<N>「<KR> → <譯名>」→ `，`@N` 是頁面當時還沒確認的單位數。每個單位列各自複製 `warning/term-missing/…`，只確認那一個單位。
- `bin/lct accept --reason '<理由>' 'termgroup/…@N'` 會展開成群組內還沒確認的每個單位的 ID，把整組警告一次記為確認。N 必須等於目前還沒確認的單位數，不符就拒絕（exit 1，什麼都不寫），代表頁面看到的已經不是現況，請重新整理頁面再貼，或改貼逐單位的 ID；ID 的群組已不在本機審核資料時也拒絕（本機審核資料來自 `.work/raw`、`.work/tw` 與 `glossary/`，輸出的 `raw_tag`、`tw_commit` 可與頁面的比對）：把 `.work/raw`、`.work/tw` 更新到頁面的 raw tag 與 tw commit，或重新整理頁面再貼。群組內的單位都確認過了，`@0` 不寫任何東西，歸在輸出的 `empty`。只傳某個單位的 ID 就只確認那個單位，群組的其他單位照舊列出。
- 規則建議分頁多一種「暫定詞」（見「詞彙檢查與暫定詞」），標題為「暫定詞：<KR> → <譯名>」。不採用的暫定詞和其他已否決的建議一樣預設隱藏，顯示時標為已否決。
- 規則建議分頁的不一致譯法可切換為「連同 JP/EN」：KR 常比 JP、EN 籠統，譯法不同可能是對的，所以每種譯法旁列出它的 JP 與 EN，卡片標出「JP/EN 可解釋」「部分可解釋」「JP/EN 相同」，並可依此篩選；`/review-page` 與 `/rules-review` 處理不一致的譯法時也會列出這些，但不因此替你決定。
- 詞彙範圍分頁（`#/r/scope`）：每個詞彙表條目在各檔案族群與頂層分群（檔案樹的頂層節點，如 `StoryData/`、`Skills`）裡，有幾個單位的 KR 命中、其中幾個真的用了條目的譯名。分頁列出「全部條目」的群組用字表，並依用字的分布提出建議：排除檔案（`not_files` 加上 `family:` 或 `group:` 樣式）、限定檔案（`files`）、詞中詞改 `substring` 或 `word`、需要人看（沒有乾淨的切法）、常被說明偏離（譯者常在註記說明不用此譯名，也許該加 `also`）。每張建議卡列出採用後少掉與多出的警告、少檢查的單位與例子，失去的檢查很多的標為預設不採用。資料由 `lct site` 與 `lct glossary scope --json` 以同一份計算（`review/scope.json`），門檻也在其中。
- 詞彙範圍的 ID 與決定：建議的 ID 是 `scope/<KR 雜湊>/<譯名雜湊>/<種類>`（種類 `not-files`、`files`、`substring`、`word`、`mixed`、`explained`），複製後貼給 `/review-page`。採用：skill 編輯 `glossary/terms.yaml` 的那個條目、在 `notes` 記日期與數字、跑 `bin/lct rules lint`；不採用或維持現狀：`bin/lct accept` 記進 `rules/declined.yaml`；`mixed` 與 `explained` 沒有具體修改，人可以不採用，或附上自己的指示（例如加 `also`、排除某族群）；另有「改為退回」（條目加 `check: hard`，`notes` 記日期、應用率與出現數）與「改回只警告」（刪掉 `check`）兩種決定。條目的 ID `glossary/<KR 雜湊>/<譯名雜湊>` 只用來帶指示，`bin/lct accept` 拒絕它。
- 詞條的官方證據：`bin/lct glossary evidence [--kr K]... [--candidates FILE.yaml] [--json]` 只讀 raw 與規則，列出每個詞條（預設全部 approved，`--kr` 可指定）在官方語言包的名稱（KR 整句相同的單位，其對齊的 JP、EN 依配對彙整，附單位 key 與數量）、keyword 名稱的說明，以及每個候選 JP/EN 譯名（條目現有的 jp、en，最常見的官方名稱，與 `--candidates` 給的）在條目適用的對齊單位中的數量（n）、命中（hits）與比率；n 只計有非空對齊文字的單位（去掉標籤與空白後為空的不算），名稱比對的是單位去頭尾空白後的整句 KR；n ≥ 10 且比率 ≥ 0.6 才 ok。條目適用的單位與批次相同：依 `files`、`not_files`（有 `files` 的條目在它的檔代表這個詞，沒設 `files` 的那一條只算其他檔），並套用長詞條優先（被更長條目蓋住的單位歸長的那條）；名稱與說明也只取這些單位；`--kr` 指定的 candidate 條目，算它若核可會適用的單位。條目的 jp 或 en 有多個詞形時，另列整組的檢查（`values`：含任一個詞形就算命中），每個詞形仍各有一列；`--candidates` 給的詞形各算一列，也整組算一次、與條目現有的詞形合起來再算一次（只有一個詞形的組不另列）。用來填 `glossary/terms.yaml` 的 `jp`、`en`、`meaning` 與 `sources`。`--candidates` 是 YAML：`<KR>: {jp: [...], en: [...]}`（只有一個時也可寫字串）。
- 用法：看 → 複製項目的文字（`ID「摘要」→ `，單筆或一組）→ 貼進 Claude Code 的對話，用 `/review-page` 說明決定。
  - 沒問題的，skill 執行 `bin/lct accept` 把規則建議與註記記進 `rules/declined.yaml`、檢查警告記進 `rules/accepted.yaml`（確認過的項目預設隱藏，建置報告也不再計入確認過的警告）。
  - 要改的，skill 寫調整（`lct adjust add`）或改規則並附重翻要求檔，讓譯文真的改變，新譯文出來前項目標「待重翻」。
  - 不清楚的，它會先問。
  - 修改都留在 `main` 工作樹，由你 commit 並 push `main`，CI 重建後網站更新。
- 需要本機有 `.work/raw` 與 `.work/tw`；ID 不是目前項目時（worktree 比網頁舊，或項目已解決）整批不寫入，更新 worktree 後再試。
- `bin/lct accept --dry-run ID...` 唯讀，印出 ID 在審核頁上的那一項；整組 ID 另印 `open_units`（頁面的 N 與目前的數），組不在目前審核資料的 ID 列在 `unknown_term_groups`，有不是目前項目的 ID 或 N 不符時 exit 1。
- `bin/lct accept --tidy` 刪除 `rules/accepted.yaml` 裡已不對應任何警告的條目，執行前同樣要先把 `.work/raw` 與 `.work/tw` 更新到最新，否則會刪掉仍然有效的條目，輸出會列出它對照的建置（`raw_tag`、`tw_commit`）。
- KR／JP／EN 原文著作權屬 Project Moon，本站非商業、供翻譯校對使用。

網站的檔案目錄與首頁：

- 首頁有族群表：每個檔案族群（`guides/routing.yaml`）的詞彙檢查是 `hard` 還是 `warn`、收哪些節點與檔數。
- 側欄是依路徑與檔名分出的群組樹：頂層節點（如 `StoryData/`、`Skills`）、子節點，再依檔名分出章節、角色、活動標記；上方有章節、角色、活動三個下拉選單，選了就只列符合的檔案，群組有命中時全部展開。

網站另有「詞彙」頁（`#/g`）：列出每個詞彙表條目、它的檢查等級（`hard`、`warn`，或 `off`：一般用語，數字只供參考）、範圍、出現與用了譯名的單位數、應用率，可搜尋文字、依族群篩選、只看有沒用譯名的或「可考慮退回」的（`#/g?only=hard`），每欄表頭都可排序（再點一次反向）。點進條目（`#/g/<a>/<b>`）看它的範圍、各群組的用字，與每個命中的單位：沒用譯名的在前，每次顯示 100 個，可依族群、分群、章節、角色、活動、來源與文字篩選；「複製這些單位」複製篩選後全部未確認的單位（`ID「TW」→ `），貼給 `/review-page` 說明決定，改為退回的流程見上面詞彙範圍的 ID 與決定。`check: off` 的條目沒有警告可確認，詞條頁只列單位供參考，不提供複製。條目的 JP、EN 有多個詞形時以「、」分隔列出。

網站的「預覽」頁（`#/pv/<檔案路徑>?u=<單位指標>`，檔案頁每個單位旁的「預覽」連結）顯示一個單位若單獨送翻會組成的請求：依哪些指引、詞彙、keywords 與上下文，以及它現有的譯文在今天的送出檢查下會是退回、收下但有警告或收下；內容與 `bin/lct batch preview <key>` 相同，唯讀，頁首標明模擬所依的規則 commit，「全文」分頁可複製送給翻譯者的完整文字。

網站還有「更新」頁（頁首的「更新」，`#/u`），列出每個 Release 和它前一個 Release 比出的變動，最新的在最上面：日期、比對的是哪一版、是遊戲更新（附 raw tag）還是重建，以及新增、KR 修改、刪除、只有譯文改變各幾個，另標出有幾個其他檔案有變；最舊的 Release 前面沒有東西可比，那一列寫「第一版，沒有可比對的上一版」，沒有連結。點進一個 Release（`#/u/<tag>`）看逐條變動：KR 修改與只有譯文改變會把舊的與新的並列，差異處標色，也標出譯文來源前後的變化（例如 `paratranz` → `claude`）；JP／EN 是目前檔案裡的（不是當時的），展開才載入，單位已不在時會寫明；可依種類、來源、檔案與原因篩選，預設隱藏不需翻譯的單位（KR 與 TW 相同的複製單位），取消勾選才看到。篩選列右側的「卡片｜表格｜依原因」切換顯示方式，表格適合一次掃過很多筆，「依原因」見下段，選擇會記在瀏覽器，重新整理後仍保持。篩選條件在網址裡，可以把網址直接貼給別人。資料來自 `tw` 上的 `.meta/history/<tag>.json`（見「運作方式」的表）。列表以 Release 的 tag 為準（`lct site` 讀 `tw` 的 tag，不是讀紀錄）：每個 Release 都有一列；紀錄還沒補上的 Release 列出名字與日期，沒有數字也沒有連結，等下一次建置補上紀錄才有；tag 沒有成為 Release 的紀錄（例如放棄的準備中版本）不列出。

每筆變動都標出原因，用來看一條規則改了哪些單位、影響多大。「依原因」檢視把變動依原因分組：`rules/*` 造成的（改寫檔、人工調整、人工調整失效、重翻申請）排在前面，依筆數多到少；其餘依 KR 改版、新增、刪除、沿用同文單位、補翻、重翻、其他、無法判定排列。組頭寫原因與規則檔 id、規則的說明（改寫檔與重翻申請是檔內的 `reason`，調整檔是檔名）、筆數與檔案數、規則檔路徑與當時規則 commit 的前 7 碼。每組預設收合，點組頭展開成前後對照的卡片；人工調整與人工調整失效的組展開後，先列出用到的各個理由與筆數，組內每張卡片也寫出該筆的理由。上方有「全部展開／全部收合」。一筆有幾個原因就出現在幾組，卡片上標出它「也屬於」哪些組。卡片與表格的每筆都有原因標籤，點了跳到「依原因」檢視，展開那一組並捲到該處（網址帶 `g=<組>`，可直接分享）；篩選列的「原因」只留某種原因的變動。原因有：

- 改寫檔（`rules/rewrite/`）、人工調整（`rules/adjustments/`；卡片在標籤旁寫出該筆的理由，表格只在標籤的提示裡）、人工調整失效（舊譯文是人工調整，新的不是，例如 KR 改了）、重翻申請（`rules/requeue/`；申請生效後要等之後的建置才翻完，可能跨好幾個 Release，依待譯清單的提示對回申請）；
- 沿用同文單位（沿用 KR 相同的另一個單位的譯文）、KR 改版、新增、刪除；
- 補翻（原本以 EN 或 KR 暫代，這次才翻成中文）、重翻（重新翻譯但不是上面的規則造成的；待譯清單記有理由時附上，例如 `structural-fail`；workflow 的 `requeue` 輸入送回的單位不是申請檔造成的，記為「重翻 requeue」；沒有理由就只寫「重翻」）；
- 其他（以上都不符合）、無法判定（推斷要用的規則檔讀不到，附說明）。

原因由 `bin/lct publish` 寫紀錄時推斷，依據兩個 Release 的 `tw`（`.meta/applied.json`、`.meta/pending.jsonl` 與譯文紀錄）和 `main` 上該 Release `rules_commit` 那一版的規則檔，網站只讀取、分組。這個功能之前的紀錄沒有原因，網站照舊的分類顯示並註明「尚未補上原因」；下一次 CI 建置執行 `bin/lct publish` 時會補齊（見「各 workflow 何時執行」的比對紀錄）。不想等遊戲更新，可在合併後手動執行一次 `rebuild.yml` 並勾選 `dry_run`：只建置、發布，不翻譯，不花費（有待譯單位時照 `dry_run` 的規則以 EN 或 KR 暫代）。要在本機檢查某個 Release 會推斷出什麼，用唯讀的 `bin/lct history make <tag>`（見「在本機使用」）。

網站還有「資料變化」頁（頁首的「資料變化」，`#/d`），列出 `raw` 分支每個快照和前一個快照相比，韓文原文在結構上的變化，最新的在最上面；點快照進到 `#/d/<raw tag>`，分五節：

- 檔案種類：以前沒出現過（或整個消失）的檔名開頭，附它的檔案數、分到的族群和所有 JSON 欄位。
- 欄位：既有的檔案種類多了或少了哪些 JSON 欄位（路徑、值的型別、出現幾處、第一處在哪個檔案）。
- 文字標記：整包原文第一次出現或完全消失的方括號名稱、具名代入符號（`{名稱}`）、`<style>` 名稱與標籤；方括號名稱分成「有對應條目」和「沒有對應條目」（後者可能是原文筆誤）。
- 檔案：新增與移除的檔案、族群與筆數；只被預設族群接手的檔案標示「沒有分流規則」。
- 檔案清單（只有 KR）：官方檔案清單、語音表、RPG 檔案清單多了或少了哪些名稱，以及韓文語言包根目錄裡沒有任何清單列出的檔（遊戲不會載入）；這一版才變成未列入的另外標示。這一節要快照帶有 `common/` 才有，也就是 `lct fetch` 開始一併抓這些檔之後的快照。
- 既有檔案的條目：兩個快照都有的檔案，條目多了或少了哪些 id。

每一節都寫了這種變化對翻譯規則與遊戲程式研究報告（`docs/research/2026-11-15-game-text-logic/`）的意義。文字內容改了什麼不在這一頁，看「更新」頁。

快照頁上方可以切換 KR、JP、EN（`#/d/<raw tag>?l=jp`）：日文、英文的資料各自和前一個快照比一次。JP、EN 的頁面最上面多一節「和 KR 不同的變化」，列出同一次更新裡只有這個語言有、或只有 KR 有的變化（例如某一邊比較早或比較晚收到同一批檔案）；列表頁在有不同的快照旁標出「JP 有 n 項和 KR 不同」。

資料由 `lct site` 從 `raw` 的 tag 算出（`data/rawdiff/`）；本機用 `bin/lct rawdiff [--from <raw tag>] [--to <raw tag>] [--lang kr|jp|en] [--json]` 可以直接看任兩個快照的比對（預設是最新的兩個、KR；`--lang jp`、`--lang en` 會一併列出和 KR 不同的變化）。遊戲程式那一面的比對是另一個工具，見研究報告的 `method/README.md`（`fingerprint.py`）。

`pages.yml` 在 `update.yml` 或 `rebuild.yml` 於 `main` 上成功結束後執行（也可以手動執行）：取得 `raw`、`tw` 與 tag 並建 worktree → `go build` 出 `lct` → `bin/lct site --out site/public/data` 輸出網站資料 → 在 `site/` 執行 `npm ci`、`npm run build` → 部署 `site/dist`。`lct site` 失敗時（例如 `raw` 與 `tw` 不是同一個 snapshot）整個執行失敗，不會用缺的或舊的資料部署，網站維持上一次部署的樣子；`TestWorkflowContract` 要求 `pages.yml` 的任何一步都不能被略過或忽略失敗。

### 一次性設定

網址是 `https://<owner>.github.io/<repo>/`，上面是這個 repo 的。fork 或搬到別的 repo 時，部署前要先做一次：到 Settings → Pages，把 Source 選為「GitHub Actions」。沒有這項設定，`pages.yml` 設定 Pages 的那一步會失敗，網站不會部署。`pages.yml` 不使用 secrets 或 variables。手動執行時請選 `main` 分支。

## GitHub Actions 設定

fork 或搬到別的 repo 時，要設定下面的 secrets 與 variables，並確認 workflow 有寫入權限。每次建置，`tw` 都照常 commit 與推送，但語言包沒變就不發 Release（見下面「細節」）。

### Secrets 與 variables

設定位置：repo 的 Settings → Secrets and variables → Actions。Secrets 在「Secrets」分頁，variables 在「Variables」分頁。

| 名稱 | 種類 | 用途 | 必填 | 預設值 | 怎麼取得 |
|---|---|---|---|---|---|
| `ANTHROPIC_API_KEY` | Secret | Claude 的 API key；只有翻譯那一步（`pipeline.yml`）和 `rules-proposal.yml` 的 action 那一步讀得到 | 要翻譯、要自動開規則 PR 時必填。沒有時仍會 plan、build 與發布，只是不翻譯，審核 Issue 會列出「翻譯沒有執行」；`rules-proposal.yml` 有新建議時會失敗 | 無 | 在 Claude Console 建立 API key；費用記在 Console 的帳戶，不是 GitHub |
| `LIMBUS_STATUS_URL` | Secret | 狀態 API 的網址，用來查最新的遊戲更新（token）。網址是第三方服務的，可能更換，所以放 secret；不會出現在記錄裡 | `update.yml` 必填；`rebuild.yml` 用不到 | 無 | 狀態 API 的完整網址（回傳最新的 `latest_token`），向維護者取得 |
| `LCT_MODEL` | Variable | 翻譯用的模型，傳給 `lct translate`；`rules-proposal.yml` 也用它作 action 的 `--model` | 要翻譯、要自動開規則 PR 時必填；沒有時與沒有 API key 一樣，不翻譯，審核 Issue 會列出「翻譯沒有執行」 | 無 | 填 Claude 的模型 ID，可用的 ID 見 Claude Console 或官方文件。換成新模型前，先確認 `pipeline.yml` 與 `review-trial.yml` 安裝的 Claude Code CLI 版本支援它：不認得的模型只會用 200K 的上下文 |
| `RULES_REVIEW_IN_CI` | Variable | 設成 `true` 時，`rules-proposal.yml` 在 CI 以 action 審查建議並開規則 PR | 選填；不是 `true` 時 CI 只數出待處理的建議，留給人在本機執行 `/rules-review`，維持成功 | 無（在本機審查） | 填 `true`。action 用的是 GitHub Actions 的用量，只適用 Agent SDK、API 等的促銷額度不能用 |
| `LCT_MAX_USD` | Variable | 每次建置翻譯花費的上限（美元），到了就停止翻譯 | 否 | 30 | 自行決定；手動執行時可用 `max_usd` 輸入蓋過 |
| `LCT_EFFORT` | Variable | 翻譯與規則審查的 effort（`low`、`medium`、`high`、`xhigh`、`max`），越高越仔細也越貴 | 否 | high | 自行決定；比較不同 effort 時改這個值，看 `.meta/translate.json` 的成本與退回率 |
| `LIMBUS_CDN_TEMPLATE` | Variable | 下載官方語言包的 CDN 網址範本，含 `{token}` 與 `{lang}` | 否 | 同 `lct.yaml` 的 `cdn_template`：`https://downloadcommon.limbuscompanycdn.org/{token}/Assets/Resources_moved/Localize/localize_{lang}.zip`（2026-11-26 起；之前的版本在 `Assets/LocalizePatch/`） | CDN 換了位置才需要設定 |
| `LIMBUS_CDN_FILE_TEMPLATE` | Variable | 下載單一檔案的 CDN 網址範本，含 `{token}` 與 `{path}`；`lct fetch` 用它抓不分語言的檔（官方檔案清單、語音表、RPG 檔案清單） | 否 | 同 `lct.yaml` 的 `cdn_file_template`：`https://downloadcommon.limbuscompanycdn.org/{token}/{path}` | CDN 換了位置才需要設定，要和上一列的語言包網址範本一起設：只設了語言包的那一個時，`lct.yaml` 的 `cdn_file_template` 不會被採用（那是另一個 CDN 的），該次快照就沒有 `common/` |

### Workflow permissions

Settings → Actions → General → Workflow permissions 選「Read and write permissions」。各 workflow 也自己宣告了所需的權限：`contents: write`（推 `raw`、`tw`、tag 與建立 Release）與 `issues: write`（開審核 Issue）；`rules-proposal.yml` 另需 `pull-requests: write`（開規則 PR）與 `id-token: write`（action 向 Claude GitHub App 換 token）。`pages.yml` 只讀 repo，需要的是 `contents: read`、`pages: write` 與 `id-token: write`（部署到 Pages），以及 `actions: read`（部署前確認這次執行查得到剛上傳的 artifact）。

### 各 workflow 何時執行

| workflow | 何時執行 | 做什麼 |
|---|---|---|
| `update.yml` | 每週四 11:35（UTC+8，cron `35 3 * * 4`）；收到 `repository_dispatch`（類型 `limbus_update`）；手動 | 向狀態 API 查最新的 token。沒有新 token、沒有待譯、沒有要套用的重翻或改寫檔，`tw` 上次建置用的就是目前的 `raw`，也沒有還欠著的 Release、沒有只保存了進度卻還沒建置的 commit，就結束。否則：下載並 snapshot 到 `raw` → plan → 翻譯 → 把翻譯進度推到 `tw` → build → 推 `tw` → 語言包有變才建立 Release → 有需要人處理的項目時開審核 Issue |
| `rebuild.yml` | push 到 `main` 且動到 `rules/**`、`glossary/**`、`guides/**` 或 `lct.yaml`；手動 | 不查狀態 API，用目前的 `raw` 重做：plan → 翻譯（規則改動後新增的待譯）→ 把翻譯進度推到 `tw` → build → 推 `tw` → 語言包有變才建立 Release → 審核 Issue |
| `rules-proposal.yml` | `update.yml` 或 `rebuild.yml` 在 `main` 上成功結束後；手動（沒有輸入） | 選規則 PR 的分支（有開著的規則 PR 就用它的，沒有就用 `rules-proposal/<日期>`）→ `bin/lct suggest` 數出還沒在任何規則 PR、也沒被不採用的建議，沒有就結束 → 有的話，`RULES_REVIEW_IN_CI` 是 `true` 才以 `anthropics/claude-code-action@v1` 執行 `/rules-review` skill（否則只在記錄留下待處理的數量，由人在本機執行），修改 `guides/`、`glossary/`、`rules/`，開規則 PR 或更新開著的那個 → 確認 PR 存在，把網址寫在 summary |
| `review-trial.yml` | 只有手動（可填 `max_usd`，花費上限，預設 5 美元） | 試跑「由 action 處理審核項目」：讀當下的 `main`、`raw`、`tw` → 沒有審核項目就結束 → 以 claude CLI 執行 `/review-ci` skill，有把握的項目寫成 `guides/`、`glossary/`、`rules/` 的修改，其餘列在說明的「需要人決定」→ 把修改與說明 commit 到新分支 `review-trial/<raw tag>-<run id>-<attempt>`，說明就是 commit 訊息，並附上花費、回合數與套用後的結果。不開 PR、不改 Issue，也不動 `main`、`raw`、`tw`；看完可以直接刪掉分支。過程的 log 是 artifact `review-log-…`，保存 90 天 |
| `story-check.yml` | 只有手動（可填 `units`，預設 3000 句；`seed`；`max_usd`，花費上限，預設 7 美元） | 讓模型逐句比對劇情舊譯（Paratranz 匯入）與 KR，只列出意思譯錯的句子，不改譯文：`docs/research/scripts/story_check.py` 依 `seed` 抽出整個檔案，每 150 句呼叫一次 claude CLI（沒有工具，提示詞是 `prompts/story-check.md`）→ 把清單、比對過的單位、花費與 token commit 到新分支 `story-check/<raw tag>-<run id>-<attempt>`。不開 PR、不改 Issue，也不動 `main`、`raw`、`tw`；看完可以直接刪掉分支 |
| `pages.yml` | `update.yml` 或 `rebuild.yml` 在 `main` 上成功結束後；手動（沒有輸入） | 取得 `raw`、`tw` 與 tag 並建 worktree → build `lct` → `bin/lct site --out site/public/data` 輸出網站資料 → 在 `site/` 執行 `npm ci`、`npm run build` → `actions/configure-pages`、`actions/upload-pages-artifact`（`site/dist`，artifact 名稱帶執行的 attempt 編號，重跑失敗的 job 也不會和前一次的同名）→ 等這次執行查得到那個 artifact（最多 2 分鐘；GitHub 有時上傳完幾秒後才查得到）→ `actions/deploy-pages`。任何一步失敗，整個執行就失敗，不部署。網址與要先做的設定見「網站」 |
| `ci.yml` | 每次 push 與 PR | `go vet`、`go test`、`lct rules lint`。PR 改到 `guides/`、`glossary/` 或 `rules/` 時另外執行 `bin/lct impact`，把影響評估寫在該次執行的 summary（見「收到規則 PR 怎麼處理」）。另有 `site` job：在 `site/` 執行 `npm ci`、`npm run typecheck`、`npm test`、`npm run build` |

`update.yml` 與 `rebuild.yml` 都呼叫 `pipeline.yml`（共同的流程，不單獨執行）。`rules-proposal.yml` 與 `pages.yml` 在它們成功結束後才執行，失敗或被取消的不執行，其他分支上的執行也不算。細節：

- 翻譯最多進行 5 小時。每一輪執行到第 100 個回合後就不再領新批次，送出手上那批就結束（`--soft-turns 100`），接著開下一輪；130 個回合是硬上限（`--max-turns 130`），用完也是正常的結束。每輪結束時，這一輪領了卻沒送出的批次：結果檔已寫好的直接替它送出（照樣經過驗證），其餘馬上釋放，下一輪就能再領，不必等鎖定的 2 小時過去；開始翻譯前也先這樣處理一次，清掉上次中斷留下的批次。Actions 的記錄每輪印出開始時的花費與待譯數、結束時用了幾個回合與花費；每領一批印出批次 ID、單位數與檔案，每送出一批印出接受、沿用、退回（其中轉人工審核）、沒送出的單位數，每輪結束印出這輪共領了幾批、幾個單位與送出的結果，翻譯結束再印出所有輪的合計（`lct translate` 執行期間會建立 `work/batches/.log.jsonl`，`lct batch next` 與 `lct batch submit` 把每一批寫進去，`lct translate` 邊跑邊讀；平常手動執行批次指令時沒有這個檔，也不會記錄）；單輪另有 90 分鐘的上限，只用來擋住卡死的執行（被它終止算錯誤，整個翻譯迴圈就此結束）。到了花費上限或時間就停止，沒翻完的留在待譯清單，下次繼續，打包時暫以 EN 或 KR 顯示。翻譯失敗只發警告，已翻的照常 build 與發布。
- 翻譯過程的 log：`lct translate` 以 `--log-dir out/translate-log` 執行，每一回合 claude 的串流輸出存成 `round-NN.jsonl`，標準錯誤存成 `round-NN.stderr`；批次的領取與送出事件存成 `batches.jsonl`，與 `.meta/translate.json` 相同的結果存成 `result.json`。這些連同 `work/batches/` 裡每一批的輸入與結果檔（`<id>.json`、`<id>.out.json`），在「Keep the translations on tw」之後上傳成 Actions artifact `translate-log-<raw tag>-<run id>-<run attempt>`，保存 90 天（公開 repo 的上限）。log 不進 `tw`，免得 `tw` 每週變大；上傳失敗或卡住（上限 10 分鐘）不影響其他步驟，沒有檔案時只發警告。工作被取消時 lct 來不及複製批次事件與寫 `result.json`，`batches.jsonl` 與 `result.json` 可能不在，批次事件改看 `work/batches/.log.jsonl`（隱藏檔，上傳時已包含）。本 repo 是公開的，登入 GitHub 的人都能下載這個 artifact；裡面只有遊戲文字、規則與譯文，沒有金鑰。下載用 `gh run download <run id>`。
- 領批次的順序與合批：`BattleKeywords*` 與 `Bufs*` 是關鍵字檔，先發，之後的批次才看得到它們定下的譯名；關鍵字批次只併同一族群的關鍵字檔。非劇情的小檔會與同族群的其他小檔合成一批，單位數上限是 `lct.yaml` 的 `batch.max_units`；劇情批次仍然一個檔一批。批次愈合愈少，輪數與花費隨之下降。
- 詞彙檢查與暫定詞：送出時，`lct batch submit` 依 `glossary/` 檢查譯文有沒有用詞條規定的譯名（詞條預設整詞比對，後接助詞也算，`match: substring` 才比對長詞裡的用法；`files`、`not_files` 限定或排除檔案，項目可寫檔名樣式、`family:<id>`（路由判為該族群的檔）、`group:<樣式>`（檔的節點）、`chapter:<數字>`、`character:<id>` 或 `event:<樣式>`（檔的章節、角色、活動標記）；`also` 列 `zh` 以外同樣正確的譯法，譯文含 `zh` 或任一 `also` 就算用了；`not_forms` 列 KR 開頭相同、接上語尾後是另一個詞的寫法（「부적합」之於「부적」），那些地方不算命中；同一處 KR 被另一個適用條目的更長命中完全蓋住時，那一處不算，長詞條優先；細節見 `glossary/README.md`）；漏用的 `term-missing` 預設只是內容警告，送出時照樣收下；只有詞條寫了 `check: hard` 才改成退回，而且 `guides/routing.yaml` 標 `glossary: warn` 的族群只警告不退回，`forbidden-term` 在這些族群照舊退回；`check: hard` 的詞條，該單位的註記（`note`）寫了這個詞條的 KR（例如說明為何在此不照詞條譯）就收下。寫了 `check: off` 的一般用語照樣注入批次，但缺譯名不警告（送出、建置、審核頁都沒有 `term-missing`，`lct audit` 與 `lct glossary scope` 也不因它產生訊號或建議），`forbidden-term` 照樣退回。暫定詞沒有 `check`，只警告。詞彙表沒有的詞，譯者可在結果檔的 `terms` 登記暫定譯名；暫定詞存在 `tw` 的 `.meta/terms.jsonl`，同一個 KR 以第一個登記的譯法為準，之後的批次會把它放進詞彙表欄位，送出時同樣檢查，審核頁也列為「暫定詞」供人決定；建置報告與審核 issue 的「暫定詞（還沒有人決定）」也列出每個生效中的暫定詞，附 KR 單獨成詞的單位數、其中用了暫定譯法的數量與沒用的單位，全都用了就可以直接加進詞彙表，有沒用的就看那些單位的上下文（`review` skill 的 `term_new`）。暫定詞只在送出批次時比對：整詞比對（KR 要以獨立的詞出現才算），KR 至少兩個字，不限檔案；對已有的譯文不產生警告。CI 的 `/rules-review` 不處理暫定詞，由人用 `term-decision` 或 `review-page` 決定。暫定詞不是規則，規則仍只在 `guides/`、`glossary/`、`rules/`。
- 語言包多出來的檔：`lct.yaml` 的 `build.copies` 列的檔名不在官方語言包裡，建置時從另一個建好的檔逐位元組複製。目前只有 `ErrorCodeMsgLocal.json`（複製 `ErrorCodeMsg.json`）：遊戲啟動、還沒下載資料之前的錯誤訊息讀的是這個檔名，而它只存在遊戲本體裡。來源檔不在 KR 裡時略過；建置報告的 `copied` 列出實際寫出的檔。
- 新版原文進來時 `lct plan` 怎麼沿用舊譯：KR 沒變的單位照舊沿用；只是換了位置的也算不變，紀錄、待譯項目與人工調整跟著搬到新位置，不重翻。換位置包括 `dataList` 中間插入或刪除條目，以及同一個條目的巢狀陣列（例如技能的 `coindescs`）中間插入或刪除一項、後面各項的索引跟著移動；後者只認同一個條目、同一個陣列裡 KR 完全相同且順序不變的項目，陣列裡沒有任何一項換索引時照舊按位置比對。KR 變了的單位進待譯清單，但新舊 KR 只差在數字時（半形數字；`[ID]`、`{0}` 這類佔位符與標籤裡的不算）不送翻譯，直接把舊譯裡的數字換成新數字。條件是：舊譯是可用的 `paratranz` 或 `claude` 譯文（不是暫代、複製、待人工審核或人寫的）、舊譯裡的數字與舊 KR 的數字完全相同且順序一致、同一個舊數字沒有變成兩種新數字，而且換完的譯文通過新譯文的檢查；紀錄只換 `zh` 與 `kr_sha`，`origin`、`model`、`batch`、`since` 都不變。凍結檔、有人工調整（含過期的調整）、原本就在待譯清單或被要求重翻的單位照原本的方式處理。`lct plan` 的摘要分別記在 `changes.moved` 與 `number_patched`（文字輸出是 `(N moved)` 與 `number-patched N`），建置報告的「自動處理的事」也列出這兩個數字。
- 數值檢查：技能、被動、狀態、關鍵字、E.G.O 飾品與恐慌的說明，程式會比對 KR 與譯文的數字。`number-mismatch` 是數字換成了別的、漏了上限（`최대 N`）或每回合、每場戰鬥的次數限制（`턴당 N회`）；`threshold-mismatch` 是條件邊界相反（`3 이상` 寫成「高於3」）。新譯文不符就退回，翻譯者對照 KR 後確認沒錯，在 `note` 寫出訊息列出的 KR 數字與理由就收下；既有譯文與人工調整只警告，審核頁可以確認「沒問題」。只是少了數字（兩句併成一句、`두 명` 寫成「兩名」）不算；`10 미만` 寫成「5～9」、`2배` 寫成「+100%」這類改寫也不算。判斷方式與例外都有測試（`internal/validate/mechanics_test.go`），遇到新的誤報就加一條。做法參考 [LCTA_ToolboxNeo](https://github.com/HZBHZB1234/LCTA_ToolboxNeo) 的翻譯檢查，程式碼是自己寫的
- 既有譯名表：`lct plan` 在每次更新（每個 raw tag）第一次執行時，從現行譯文的名稱欄位（`lct.yaml` 的 `names.fields`；寫欄位名稱是每個檔都算，寫「檔名:欄位」只算那個檔）整理既有譯名，寫進 `tw` 的 `.meta/names.json`，並把在不同族群、欄位或說話者出現的同一句 KR 與它的單位整理到 `.meta/same-text.json`（不到 10 個字的短句容易一詞多義，只在 KR、JP、EN 都相同時才算同一句，而且以檔為單位：同族群、同欄位但在別的檔也算；短句仍不跨檔自動沿用，只當參考）；同一個 raw tag 之後的 plan 沿用，不重算（`names.fields` 改了才重算名稱表）。批次找文字裡提到的名稱時，換行當成空格（人格稱號常寫成兩行）；2 個字的名稱容易和一般詞混淆，除非加引號否則不提示，要固定譯法就加進詞彙表。批次把單位用到的名稱放進 `names`、同句在其他組切批次當下的譯文放進 `refs.same_text`（同一次更新先送出的譯文也算），只是參考。送出時名稱欄位的譯法與既有譯名不同（JP 或 EN 對得上、`note` 沒寫出 KR）會退回（`name-differs`），`note` 寫出 KR 原詞與理由就收下；建置與網站對既有譯文仍只警告；這批第一次登記的暫定詞與名稱表或舊譯不同時（`lct` 掃一次舊譯，含 KR 的舊譯至少 5 個單位、不到一半用這個寫法，或名稱表的譯名不是它），同一次送出裡用了這個寫法的單位（KR 含這個詞、譯文含這個寫法；不論有沒有登記）都退回（`term-differs`），訊息附舊譯的寫法與例句，`note` 寫出 KR 原詞與理由才收下；這樣收下的暫定詞照樣記下但不生效，送出結果的 `terms_differ` 附舊譯例句。建置報告與審核 issue 列出「與既有譯名不同的新譯」，`lct suggest` 提出 `name/<kr>`：人決定統一就加詞彙條目（以既有譯名為準）與改寫檔，決定保留就寫進 `rules/declined.yaml`。詞彙表的條目永遠優先於名稱表。網站的「詞彙」頁連到「既有譯名」頁，可以查這份表（只看，決定在審核頁做）
  - 名稱表記下每種寫法的來源：只出現在本專案自己翻過的單位、Paratranz 舊譯與人工調整都沒有的寫法標 `own`，排在有舊譯依據的寫法之後。`own` 的寫法照樣用（同一個名稱才不會有兩種寫法），但不能蓋過舊的譯文；審核 issue 把它標成「本專案新譯」
  - 「與既有譯名不同的新譯」不列這三種提及：名稱整個落在更長的詞彙表條目裡（例如「불안정 E.G.O」裡的「불안정」）；單位重翻前的譯文在同一個名稱上本來就是這個寫法（沿用舊譯，不是這次才不同）；譯者的 `note` 寫出了這個 KR 原詞（多半是說明這裡是一般用語，不是那個名稱）
- 重翻時保留舊譯：單位因 KR 有改而重翻（`kr-changed`）時，KR 沒變的行要原樣沿用舊譯，名稱也不換（`prompts/translate.md` 的「既有譯文」）。送出時紀錄會記下重翻前的 KR 與譯文（`prev_kr`、`prev_zh`），建置逐行比對：KR 沒變、譯文卻不同的行，連同譯者備註列進建置報告與審核 issue 的「原文沒變的段落被改寫」。比對前先把舊譯套用一遍 `rules/rewrite/` 的改寫檔（只套用會改到這個單位的），改寫檔造成的差異是人決定的，不算譯者改的、不列出；人工調整過的單位本來就不比對。改得對就勾掉；要維持舊譯就用 `lct adjust add` 寫回去
- 建置報告的「這次重翻的單位與舊譯的差異」是一張表：每個因 KR 有改而重翻的單位一列（改了好幾段就好幾列），列出 KR 改了哪裡、譯文跟著改了哪裡（只顯示有差異的那一段），最後一欄是「原文沒變卻被改寫」的行數。報表在該次執行的 summary 與 `tw` 的 `.meta/reports/`，發佈後可以對著這張表快速看過這次的譯文；超過 200 個單位時只列前 200 個，全部在 `.meta/build.json` 的 `retranslated`
- 建置報告的「驗證警告」分兩欄：「全部」是目前所有譯文的警告數，「這次新譯」是其中這次更新才翻的單位，用來看這次更新有沒有帶進新的問題
- 翻譯時每一輪（Claude Code 的一次執行，最多 100 個回合）結束，`lct translate --push-each-run` 就把已翻的內容 commit 並推到 `tw`（commit 訊息 `translate: keep the progress of <raw tag>`，沒有變動就不 commit；推送失敗只發警告，下一輪再推）。所以 runner 中途掛掉，最多只損失正在進行的那一輪。翻譯一結束（包括失敗、被取消或逾時），再把剩下的（最後一輪、`.meta/translate.json`）commit 並推上去；沒有變動就不 commit，但照樣推一次，把前面推送失敗、還留在本地的 commit 推上去（沒有新東西時推送什麼都不做）。這次推送緊接在最後一輪的推送之後，GitHub 偶爾會拒絕（`missing necessary objects`：接收的伺服器還沒看到前一次推送），所以 pipeline 每次推 `tw` 失敗都會在 2、4、8、16 秒後重試，最後一次也失敗才讓步驟失敗。之後 build、發布或推送失敗，已付費翻好的內容也不會丟掉；build 與發布的 commit 接在它們後面。
- 「沒事可做」還要看三件事，任何一件不成立就不算沒事可做：
  - `tw` 上次建置的 raw tag（`tw` 的 `.meta/build.json` 的 `raw_tag`）是不是目前 `raw` 的 tag；`tw` 落後 `raw`（例如上次翻完卻沒建置成功），或讀不到那個檔，這次會補建置與發布。
  - 有沒有還欠著的 Release：`bin/lct publish --check` 只讀 `tw` 的 git 狀態（HEAD、tag、檔案樹），`tw` 的語言包和最新的 Release 不同、HEAD 又沒有 Release 的 tag（上次 `tw` 推上去了，Release 卻沒建成），這次會補建立。
  - `tw` 最後一個 commit 的標題是不是以 `translate: keep the progress of` 開頭：保存進度之後 build 失敗，語言包仍和最新的 Release 相同，上一項看不出來，靠這一項補建置。
- Claude Code CLI 在單獨的一個步驟安裝，那一步沒有 `ANTHROPIC_API_KEY`；key 只在執行 `lct translate` 的那一步。安裝失敗時不翻譯，照常 build 與發布，審核 Issue 列出「翻譯沒有執行」與原因。執行時設定 `DISABLE_AUTOUPDATER=1`，CLI 不會在執行中更新自己。每次執行都帶 `--disallowedTools "Read(./.git/**)"`：翻譯讀得到遊戲原文與譯者備註，那些文字誰都能寫進去，而 checkout 的 token 在 `.git/config`，所以 `.git/` 不讓它讀（同 `rules-proposal.yml`）。
- 語言包沒變就不發 Release：只有語言包的內容和最新一個 `zh-TW-*` Release 不同時才建立。比較這次的 `tw` commit 與該 Release 的 `LimbusCompany_Data/` 檔案樹（git blob），不含 `Info/version.json`（它記錄規則 commit、建置時間、模型與花費，每次建置都不同）。相同就不建立，`tw` 照常 commit 與推送，該次執行的 summary 會寫「語言包與 `<tag>` 相同，這次不建立 Release」。
- 比對紀錄 `.meta/history/<tag>.json`（`tw` 上，給網站的更新頁用）：每個 Release 和它前一個 Release 比出的變動，含新增、原文修改、刪除與只有譯文改變的字串，以及語言包裡其他有變的檔案。`bin/lct publish` 在 commit 之前寫：這次要發的 Release（tag 取 `bin/lct publish` 給的下一個）和最新的 Release 比，語言包有變才寫；沒有任何 Release 時不寫，最舊的 Release 前面沒有東西可比，也沒有紀錄。同一個 tag 還沒發之前重跑，紀錄會依當時的內容重寫。紀錄放在 `.meta/` 底下，不影響「語言包有沒有變」的判斷。已有的 Release 缺紀錄（這個功能之前發的）時，同一次 `bin/lct publish` 會逐一補上，每個和它前一個 Release 比，補齊後再跑就不再有新的；補齊用 `tw` 的 Release tag 與 `raw` 的 tag 讀當時的內容，Release 或它用的 raw tag 讀不到，那一個就補不成，只在 stderr 印 `lct: warning: history: …`、JSON 的 `history_warnings` 列出原因，不影響 commit 與 Release，等 tag 補回來再跑一次即可。`history` 列出這次寫入的紀錄的 tag。紀錄的 `causes_version` 低於目前的版本（含沒有這個欄位的舊紀錄）時，同一次 `bin/lct publish` 也會用同樣的方式重做，並用 `main` 上該紀錄的 `rules_commit` 讀當時的規則推斷每筆的原因；重做過就是目前的版本，之後不再重做。讀不了的紀錄檔不會被覆蓋，只印警告。
- 審核 Issue 的標題是「審核：YYYY-MM-DD 更新」（日期取 raw tag 的日期）；沒有需要處理的項目時不開。同一個 raw tag 重跑時，內容會留言在還開著的同名 Issue，不另開新的。完整報表在該次執行的 summary。翻譯者在 `work/problems.md` 回報的任務或環境問題也會列在 Issue 的「翻譯時回報的問題」（只列這次翻譯新增的）。本機的 `bin/lct review`（或 `review` skill）從 `.work/tw` 印出同樣的項目。
- 所有會寫入 `raw`、`tw` 的執行共用 concurrency 群組 `lct-state`，一次只跑一個。GitHub 的群組最多一個執行中、一個等待中，新的等待會取代舊的等待；如果某次被取代，到 Actions 頁面手動執行一次即可。`pages.yml` 只讀 `raw`、`tw`，用自己的群組 `pages`（`cancel-in-progress: false`），一次部署一個；每次都用當時的分支建置，被取代的那次不會漏掉什麼。
- GitHub 只從預設分支執行排程，公開 repo 連續 60 天沒有活動會停用排程（到 Actions 頁面重新啟用）。排程在整點附近可能延遲。

### 規則 PR 要先設定的事（`rules-proposal.yml`）

1. **安裝 Claude GitHub App**：到 https://github.com/apps/claude 安裝，授權給這個 repo。action 以這個 App 的身分開 PR（`id-token: write` 讓它換到 App 的 token）。以 App 開的 PR 才會觸發 `ci.yml`，影響評估才會出現在 PR 上；用 workflow 自己的 `GITHUB_TOKEN` 開的 PR 不會觸發其他 workflow。
2. 設定 `ANTHROPIC_API_KEY` 與 `LCT_MODEL`（見上表）。
3. `rules-proposal` label 不必先建立：`lct proposal publish` 開第一個規則 PR 時會建立。
4. action 裡的 skill 以 `lct proposal publish` commit、推分支並開 PR，它需要 GitHub 的 token（環境變數 `GH_TOKEN` 或 `GITHUB_TOKEN`）。如果 action 那一步的記錄裡 `lct proposal publish` 回報拿不到 token（`gh needs a token`），改用 workflow 自己的 token：
   1. 在 `rules-proposal.yml` 執行 `anthropics/claude-code-action@v1` 的那一步加上 `env:`，內容是 `GH_TOKEN: ${{ github.token }}`。
   2. 到 Settings → Actions → General 勾選「Allow GitHub Actions to create and approve pull requests」。
   3. 這樣開出或更新的 PR 是 `github-actions` 的，不會觸發 `ci.yml`：每次 PR 開出或更新後，到 PR 頁面按「Close pull request」再按「Reopen pull request」，`ci.yml` 才會執行並附上影響評估。
   4. `go test ./...` 的 `TestWorkflowContract` 要求 action 那一步沒有 `GH_TOKEN`，同一個 commit 要拿掉 `cmd/lct/contract_test.go` 裡的這項檢查與它的測試案例，並把改了什麼記在這裡。
5. 擋住 token 外洩：action 讀得到遊戲原文與譯者備註，那些文字誰都能寫進去，所以 checkout 設了 `persist-credentials: false`（token 不留在 `.git/config`），`claude_args` 也用 `--disallowedTools "Read(./.git/**)"` 不讓它讀 `.git/`；`lct proposal publish` 另外拒絕含有 `ghp_`、`gho_`、`ghs_`、`ghu_`、`github_pat_`、`x-access-token`、`eC1hY2Nlc3MtdG9rZW46`（`x-access-token:` 的 base64）、`AUTHORIZATION: basic`、`sk-ant-` 的說明與規則檔修改。因此 action 之前的步驟以匿名方式 fetch（公開 repo 沒有問題）。如果 action 那一步的 `git push` 因為沒有憑證而失敗（記錄裡是 `could not read Username` 或 `Authentication failed`），把 checkout 那一步的 `persist-credentials: false` 刪掉（回到預設，token 留在 `.git/config`），`--disallowedTools "Read(./.git/**)"` 一定要留著；`TestWorkflowContract` 同樣要求 `persist-credentials: false`，同一個 commit 拿掉那項檢查與它的測試案例，並記在這裡。
6. 這次有沒有真的提出建議，由最後一步檢查：skill 把結果寫在 `work/proposal/outcome.txt`（`published`、`nothing: <理由>` 或 `failed: <原因>`）。`published` 時，規則 PR 的說明要有一個開始前不存在的建議，否則算錯誤（`lct proposal publish` 被拒絕時 action 不會失敗，不檢查的話已經開著的 PR 會讓這次顯示成功）；`nothing: …` 只在記錄與 summary 留下理由，維持成功，但 `nothing: 本機…` 是錯誤（skill 沒讀到 `lct proposal start` 寫的 `work/proposal/started.json`，以為在本機而沒有發布）；沒有這個檔或其他內容都是錯誤。沒有設定 `LCT_MODEL` 時 action 不執行，記錄有警告，結果記為 `nothing:`，維持成功；`RULES_REVIEW_IN_CI` 不是 `true` 時也不執行，記錄有 notice 寫明有幾個建議等人在本機執行 `/rules-review`，結果記為 `nothing:`，維持成功。

### 手動執行的輸入

到 Actions 頁面選 workflow，按「Run workflow」。

| 輸入 | 用在 | 說明 |
|---|---|---|
| `force` | `update.yml` | 即使官方原文沒有更新（token 與 `raw` 的快照相同），也重新下載，且不因「沒事可做」而結束，照樣 plan、build、推 `tw`；語言包有變才建立 Release |
| `requeue` | 兩者 | 一個檔名或 glob（例如 `StoryData/S1*`）：plan 之後把這個範圍的譯文送回待譯清單重翻，提示為「手動執行 workflow 要求重翻」。只能給一個範圍（相當於 `lct requeue --file`） |
| `max_usd` | 兩者 | 這次翻譯花費的上限（美元）；空白時用 `LCT_MAX_USD`，再沒有就是 30 |
| `dry_run` | 兩者 | 勾選時不翻譯（不花 API 費用）；plan、build 與發布照常，待譯的部分以 EN 或 KR 暫代 |

## 人工介入

人不直接改 `raw`、`tw` 或 Release。想改譯文或規則，都寫成檔案、經由 `main`（commit 與 push，或開 PR 合併）：

| 想做的事 | 放在 | 怎麼做 |
|---|---|---|
| 修正某個單位的譯文 | `rules/adjustments/` | 用 `adjust` skill，或 `bin/lct adjust add`；只在該單位的 KR 沒變時有效，KR 改了就會重翻，舊調整當參考 |
| 要求某個範圍重翻 | `rules/requeue/` | `bin/lct requeue --file GLOB --reason R --to-file TOPIC`；CI 套用一次，之後不再套用 |
| 複查既有譯文的品質 | `rules/requeue/` | `bin/lct audit [--wave-size 500] [--wave N] [--usd-per-unit X]`：依品質訊號（不一致 3、缺譯名且 EN／JP 同義 3、長度比 2、缺譯名 1、其他格式警告 1）排序並分波，估計每波重翻費用（預設由 tw `.meta/translate.json` 的 `cost_usd /(pending_before − pending_after)` 推算，算不出來為 null；輸出的 `rate_source`、`rate_units` 說明費率依據），不寫任何檔。單位的 key 只在加 `--wave N` 或 `--to-file` 時列出（`--to-file` 沒給 `--wave` 就寫第 1 波）。「不一致」只算群組中唯一最大形式以外的單位（並列最大則全部算），JP／EN 已能解釋差異的群組不算；`human` 來源的紀錄不列入。加 `--to-file TOPIC` 才寫檔：該波依訊號組合各寫一份 `rules/requeue/<日期>-audit-TOPIC-<訊號>.yaml`（例如 `…-audit-TOPIC-inconsistent-format.yaml`），每份的原因只描述該組合的訊號，格式同 `lct requeue --to-file`，合併後 CI 套用一次 |
| 對既有譯文做機械式改寫（例如統一寫法） | `rules/rewrite/` | 寫改寫檔（格式見設計文件 §11.1）；CI 套用一次，不送回翻譯 |
| 決定暫定詞 | `glossary/`，或 `rules/declined.yaml` | 採用：在 `glossary/terms.yaml` 新增該 KR 的詞條（`status: approved`，譯法可與暫定的不同；用 `term-decision` 或 `review-page` skill），詞彙表一有這個 KR，暫定詞就不再生效、也不再列出；不採用：`bin/lct accept --reason '<理由>' 'term-new/<KR>'`（ID 加單引號，KR 可能含空格；記進 `rules/declined.yaml`，該暫定詞不再出現在審核頁） |
| 改進翻譯規則 | `guides/`、`glossary/`、`rules/fields*.yaml` | 改檔案；`glossary/` 的譯名是預設譯名，`check: hard` 的條目缺譯名才退回。規則改了不會自動重翻舊譯文，要重翻必須另外要求。CI 也會提出建議，見「收到規則 PR 怎麼處理」 |

合併到 `main` 後，`rebuild.yml` 會自動執行。重翻要求與改寫檔每個只套用一次（套用過的記在 `tw` 的 `.meta/applied.json`）。

## 收到規則 PR 怎麼處理

每次 `update.yml` 或 `rebuild.yml` 成功之後，`rules-proposal.yml` 會看建置與 plan 發現了什麼規則還沒回答的事：同一句 KR 的不同譯法、新說話者、新欄位、新檔案、譯者的備註、詞彙候選，以及 key 已移動或過期的人工調整。有新建議就由 `rules-review` skill 改 `guides/`、`glossary/`、`rules/`（指引的依據寫進 `docs/guides-evidence/`），開一個規則 PR：

- 分支 `rules-proposal/<日期>`（同一天用過就接 `-2`、`-3`），label `rules-proposal`，標題「規則建議：YYYY-MM-DD」，目標分支 `main`。
- 說明逐項列出建議的內容、理由、證據（key、KR、現行譯文、出現次數），最後是影響評估。要重翻的範圍附在 `rules/requeue/*.yaml`。
- 每次執行最多處理 8 個建議（依 `lct suggest` 的順序），其餘的下次執行再處理；譯者備註只在發現它的那次建置之後提出一次。
- 同一時間最多一個開著的規則 PR。已有的話，新建議加進同一個 PR（分支多一個 commit，說明多幾個項目），不另開。每次加之前，`lct proposal start` 會把 `main` 合併進這個分支（程式、skill 與規則就是 `main` 目前的樣子）；合併有衝突就停下並列出衝突的檔案，到分支上把 `main` 合併進去、解掉衝突再重跑。
- 每個項目的第一行是 `<!-- suggestion:<id> -->`，`lct` 靠它知道 PR 有哪些建議；這一行只放標記，標記夾在其他文字中間就不算。編輯說明時不要在這一行加字；除非整個項目都不要，否則不要刪這一行。
- 「需要人決定」一節是 skill 沒有把握的項目：只有標記、一行理由與證據，沒有改任何檔。採用就在 PR 分支補上修改，並在合併前把該項的一節移到「需要人決定」標題之上（留在這一節的項目，`lct proposal start` 不算已處理，會再提出）；不要就照下面第 2 點記進 `rules/declined.yaml`；沒處理就合併的話，這一節的項目都還沒決定，下次執行會再提出（不一致譯法也一樣）。
- 影響評估：PR 改到 `guides/`、`glossary/` 或 `rules/` 時，`ci.yml` 執行 `bin/lct impact`，算出新規則會讓多少既有譯文出現新的硬性問題（舊規則是 `main` 的）。結果在該次 `ci` 執行的 summary（PR 的 Checks 頁籤）。找到有問題的譯文不算失敗，是讓你決定要不要重翻。

怎麼處理：

1. **直接改 PR**。可以改 PR 分支上的檔案，也可以改說明。CI 之後再往同一個 PR 加建議時，會從分支與說明目前的樣子接著做，你的修改會保留。
2. **不要的項目**：把它的 id（說明裡 `<!-- suggestion:` 後面的字串）記進 `rules/declined.yaml`（`id`、`reason`、`date`，`reason` 必填），並還原那一項對規則檔的修改，再合併。之後 `lct suggest` 不會再提這個 id。`bin/lct rules lint` 檢查格式。
3. **合併或關閉**：
   - 合併：`rebuild.yml` 依新規則重建。附有的 `rules/requeue/*.yaml`，合併就是同意重翻，只套用一次。規則改了不會自動重翻舊譯文，沒有附重翻要求檔的項目，舊譯文維持原樣。
   - 關閉而不合併：PR 裡所有項目都視為不採用，不再提出。想留的項目先移到別處。

本機也可以用 Claude Code 執行 `rules-review` skill，流程相同，只是最後不開 PR：修改留在工作樹，由你檢查後 commit 到 `main`。

## 在本機使用

需要 Go（版本見 `go.mod`）與 git。

```sh
git clone https://github.com/tool-jx3/limbus-translate.git
cd limbus-translate
go build -o bin/lct ./cmd/lct
```

`lct` 讀兩個 worktree：`.work/raw`（原文快照）與 `.work/tw`（現行譯文）。新 clone 要先從 `raw`、`tw` 分支建立：

```sh
git fetch --tags origin raw tw
git worktree add .work/raw raw
git worktree add .work/tw tw
```

之後 `bin/lct search`、`bin/lct pending --count`、`bin/lct build` 等指令（`bin/lct help` 列出全部，都支援 `--json`）就能在本機執行。`bin/lct search --full` 另列每個單位的官方 JP、EN 與譯者的 note。`.work/`、`bin/`、`out/` 不進版控。

- 提交前執行 `go vet ./... && go test ./...`；動到 `site/` 時另外執行 `cd site && npm ci && npm run typecheck && npm test && npm run build`（Node 版本見 `site/.nvmrc`）。
- 看某個單位單獨送翻會得到什麼批次（族群、指引、詞彙、上下文、待譯原因）以及它現有的譯文在送出檢查下的結果：`bin/lct batch preview <key>`（加 `--json` 輸出 `batch`、`state`、`pending`、`record`、`notes`、`check`）。唯讀，不寫租約、嘗試次數或紀錄；`copy` 紀錄與不在 KR 的 key 會回報錯誤（exit 1）。
- 基準樣本（量譯文品質）：`bin/lct gold sample` 每個族群從非 copy、有紀錄的單位中，依 `sha256(種子|key)` 抽 20 個（`--per-family`、`--seed`，預設種子 20261107）寫進 `rules/gold.yaml`；檔案已有判定時拒絕，`--force` 才覆蓋。人逐一看過後用 `bin/lct gold set <key> <correct|wrong|unsure> [--note 說明]` 記判定（同時記下判定當時的譯文與 UTC 日期），`bin/lct gold report` 依族群與來源列 judged、correct、wrong、unsure、accuracy（correct/(correct+wrong)）與 stale（現有譯文已不是判定的那一句）。沒有 raw 工作樹（`.work/raw` 不存在）時 `gold report` 仍 exit 0，只依 `gold.yaml` 輸出並標 `kr_unknown`（KR 缺漏數未知）；raw 在但缺 `kr`、`en` 或 `jp` 目錄則是系統錯誤（exit 2）。`rules/gold.yaml` 只由 `lct gold` 修改；`lct site` 另輸出 `data/gold.json`（沒有樣本時是 `{"units": []}`）。網站的「基準」頁（`#/gold`）依族群列出樣本（KR、JP、EN、TW、來源、現有判定、過時標示）與 report 表，每個單位可選「正確／有誤／不確定」並寫說明（暫存在瀏覽器的 localStorage），「複製判定」產生每行 `gold <key> <correct|wrong|unsure> <說明>`，貼給 `/gold-review`，它逐行執行 `bin/lct gold set`，最後 `bin/lct gold report`；修改只留在 `main` 工作樹，由人 commit。
- 檢查某個 Release 的比對紀錄：`bin/lct history make <tag> [--json] [--out 檔案]` 用 `tw` 的 Release tag、`raw` 的 tag 與 `main` 的規則 commit 重新產生該 Release 對前一個 Release 的紀錄。唯讀：不寫 `tw`、不動任何 ref；預設印出各原因與各規則的筆數（多的在前）和無法判定的筆數，`--json` 印整份紀錄；`--out` 把整份紀錄（JSON）寫到指定檔案，這時標準輸出只印摘要（加 `--json` 時是摘要的 JSON，不是紀錄；要紀錄就看檔案）。tag 不是 Release 或是第一版（沒有前一版）時是使用者錯誤（exit 1）。用來驗收與除錯，不取代 `bin/lct publish` 寫的紀錄。
- 本機預覽網站：先 `bin/lct site --out site/public/data` 輸出資料（要有 `.work/raw` 與 `.work/tw`），再 `cd site && npm run build && npm run preview`。`site/public/data/`、`site/dist/`、`site/node_modules/` 不進版控。
- 用 Claude Code 開啟本 repo，可以使用 `.claude/skills/` 的 skill：`translate-pending`（翻譯待譯清單）、`adjust`（人工調整）、`weekly-update`（在本機演練每週更新，結果只留在 `out/`）、`rules-review`（把 `lct suggest` 的建議整理成規則修改）、`review`（依 `lct review` 帶你逐項處理審核 Issue 的項目）、`review-ci`（CI 試跑用的審核，由 `review-trial.yml` 執行，不在本機用）、`review-page`（處理你從審核頁貼上的項目 ID）、`term-decision`（逐個決定詞彙表的候選條目）、`gold-review`（記下從基準頁貼上的判定）。模型由環境變數 `LCT_MODEL` 提供。
- 本機的 `.work/` 與 CI 的不是同一份。`raw`、`tw` 分支與 Release 只由 CI 寫入，不要 push；改動一律走 `main`。

設計與實作計畫見 `docs/superpowers/specs/` 與 `docs/superpowers/plans/`。
