---
name: translate-pending
description: 依規則翻譯待譯清單；由 `lct batch next／submit` 取批次與送出
disable-model-invocation: true
allowed-tools:
  - Bash(bin/lct batch *)
  - Bash(bin/lct pending *)
  - Bash(bin/lct search *)
  - Bash(go build -o bin/lct ./cmd/lct)
  - Read(./**)
  - Edit(./work/**)
---

# 翻譯待譯清單

一次領一個批次，翻完、送出，再領下一批，直到沒有批次可領。指令都在 repo 根目錄執行。

## 限制

- 只寫 `work/` 底下的檔案，也就是 `work/batches/<id>.out.json` 與 `work/problems.md`（見「回報任務或環境的問題」）。不改 `.meta/`、指引、詞彙表、規則（`guides/`、`glossary/`、`rules/`）或其他任何檔案；狀態只經由 `bin/lct` 改變
- 規則有問題、不清楚或互相矛盾時，照最合理的方式翻，並寫在該單位的 `note`
- 執行 `bin/lct` 時不加 `--model`：模型由環境變數 `LCT_MODEL` 提供；沒有設定時 `batch submit` 會失敗，就停止並回報

## 流程

0. 執行 `go build -o bin/lct ./cmd/lct`。每次開始都執行（增量建置，很快）；失敗就停止並回報
1. 執行 `bin/lct batch next --json`
   - exit code 不是 0：停止，回報錯誤訊息
   - 結果為 `{"batch": null}`：沒有批次可領（有 `stopped` 時是這次執行的回合已用完，一樣照下面結束，下次執行再領）。執行 `bin/lct pending --count --json`，回報它的結果、這次送出的批次數，以及 `released` 不是空的批次與其中的 key（見「退回」），然後結束
   - 否則記下 `batch`（批次 id，以下寫作 `<id>`）、`path`（批次檔）與 `units`（單位數）
2. 讀批次檔，格式見 `schemas/batch.schema.json`。檔案長時分段讀，確定讀到全部 `units`。劇情以外的批次可能含同族群的多個檔案（`files`），每個單位的 `file` 是它所在的檔案，依檔名判斷的事（語氣）以單位的 `file` 為準；`glossary` 條目哪些單位要用，看條目的 `units`。讀 `prompts/translate.md`，再依序讀批次 `guides` 列出的檔案。讀過的檔案只有在內容仍完整留在上下文中時才可以不重讀；不確定就重讀
3. 依 `prompts/translate.md` 翻譯全部單位，寫成 `work/batches/<id>.out.json`，格式見 `schemas/batch-out.schema.json`；物件數要等於 `units`。詞彙表沒有、但應統一譯法的名稱，除了 `note`，也在該單位的 `terms` 登記 `{kr, zh}`（`kr` 用 KR 原文中的完整詞），規則見 `prompts/translate.md`
   - 批次的資料不夠判斷既有譯文怎麼寫時，用 `bin/lct search --json --limit 20 --text '<正規表示式>'` 查：比對 KR 或譯文，結果把兩者並列。這次更新已送出的譯文只有這樣查得到，`.work/tw/LimbusCompany_Data/` 是上次建置的內容，還沒有它們。結果是整段文字，查常見的詞時用 `--file 'Skills*'` 之類的樣式縮小範圍；只想看句式片段時，用 `grep` 查 `.work/` 也可以
   - 一次只執行一個指令，不接 `|`、`;`、`&&` 或 `echo`：沒有列在工具清單的指令會被擋下
4. 執行 `bin/lct batch submit <id> --json`：
   - exit 0：全部收下
   - exit 1 且有 JSON 結果：有單位被退回，依下方「退回」處理
   - exit 1 但沒有 JSON 結果：錯誤訊息若說 out 檔不存在或無效，修正後重送，最多重試一次；仍失敗，或是其他錯誤，就停止並回報
   - exit 2：停止，回報錯誤訊息
   - 每次送出後都檢查 `released`（見「退回」）
5. 回到第 1 步

## 退回

`batch submit` 的結果有 `accepted`、`rejected`（`[{key, errors: [{code, severity, class, message}]}]`）、`to_fix`、`warnings`、`needs_review`、`released`，另有 `terms`（新記下的暫定詞數）與 `terms_skipped`（略過的登記與理由，不影響單位，不必處理）。

`term-differs` 退回：這次第一次登記的暫定詞與既有譯名或舊譯不同，用了這個寫法的單位都退回，`message` 列出舊譯的寫法與例句。指的是同一個東西就改用舊譯的寫法，並把那筆 `terms` 拿掉；語境真的不同才保留寫法，在 `note` 寫出 KR 原詞與理由。

`number-mismatch`、`threshold-mismatch` 退回：說明文字的數字、上限、次數限制或條件邊界與 KR 不同，`message` 列出兩邊的差異，`numbers` 是有疑問的 KR 數字。逐一對照 KR 修正；確認譯文沒錯（只是換了說法）才保留，在 `note` 寫出 `numbers` 的每個數字與理由。

`terms_differ` 是這樣收下（`note` 寫出了 KR 原詞）、與既有譯名或舊譯不同的暫定詞（`existing` 是名稱表的既有譯名，`old_units` 是 KR 含這個詞的舊譯單位數，`old_with` 是其中含暫定譯法的，`examples` 是舊譯例句）：已記下但沒有生效，之後的批次不會帶它。

- **要修正的單位**是 `to_fix` 列出的 key；`rejected` 裡的其他單位不再處理（已用完嘗試次數，或不能重送）
- **修正方式**：依 `errors` 的 `message` 修正（`severity` 為 `hard` 的一定要改）。保留整個 `work/batches/<id>.out.json`，只就地修改要修正的單位的條目，其他條目與 `note` 都不動，再執行 `bin/lct batch submit <id> --json` 送出整個檔案。用同一個 `<id>`：這些單位的租約仍屬於這個批次。已收下的單位重送不會有影響；不處理的單位會再被退回，不必理會。重複到沒有要修正的單位為止
- 嘗試次數由 `lct` 計算，到上限的單位會出現在 `needs_review`，不必自己數
- `warnings` 的單位已經收下，不必處理。沒有 `key` 的一筆 `code: rules-dirty` 是整批的警告：規則有沒 commit 的修改，這批紀錄記下的規則 commit 不含這些修改；照樣繼續，在 `work/problems.md` 記一行
- `released` 不是空的，表示 out 檔漏了這些單位。這是錯誤，不可忽略：在 `work/problems.md` 記下批次 id 與這些 key（它們已放回待譯清單，之後會再發放）

## 回報任務或環境的問題

CI 裡沒有人看這次執行的最後回報。任務或環境本身有問題時，在 `work/problems.md` 加一行，寫明哪個批次、哪個指令或檔案、哪裡不對，例如：批次檔缺欄位或讀不到、`lct` 失敗卻沒有說明、錯誤訊息與實際情形不符、指引指向不存在的檔案。不寫金鑰、權杖或檔案內容。每次更新後由人閱讀，執行中不會有人回覆：寫完照常繼續，要停止的情形照「流程」的規定。翻譯規則的疑問照舊寫在單位的 `note`。
