# 保存翻譯過程的 log

日期：2026-12-17。狀態：使用者已核可（2026-12-17）。

## 目的

每週更新後要檢視翻譯過程、開「翻譯流程改善」PR（#42、#46）。現在能看的只有結果：`.meta/units` 的譯文與模型、規則 commit、批次 id，`.meta/notes.jsonl`，建置報告，審核 issue，以及 Actions log 裡每批的收下／退回數。

過程本身在翻譯結束時就丟了：

- 模型的 transcript：`lct translate` 以 `--output-format stream-json` 執行 claude，輸出只留在記憶體裡數回合、算費用（`internal/translate` 的 `streamWatch`）。transcript 裡有模型讀了哪些檔、每次 `batch submit` 的完整 JSON（退回理由、警告、`terms_skipped`、`terms_differ`）、退回後怎麼改 out 檔，以及最後的回報
- 批次紀錄 `work/batches/.log.jsonl`：`lct translate` 結束時刪除
- 批次檔 `work/batches/<id>.json`、`<id>.out.json`：在 gitignore 的 `work/` 裡，runner 結束就消失
- `.meta/translate.json` 只保留最後一次

目標是讓事後分析能回答「模型為什麼這樣翻、哪裡被退回、怎麼改的、每批拿到什麼參考」。

## 使用者的決定

- **存成 Actions artifact**（2026-12-17，決定卡片選 A）：不 commit 到 tw 或新分支。公開 repo 的 artifact 最多保存 90 天，分析通常在更新當週完成，90 天就夠了。

## 做法（已選 A）

| 做法 | 取捨 |
|---|---|
| **A. Actions artifact（選用）** | repo 不變大，改動最少；90 天後刪除；公開 repo 任何登入 GitHub 的人都能下載（內容是遊戲原文、規則與譯文，本來就公開，沒有金鑰） |
| B. commit 到 tw 的 `.meta` | 永久保存；tw 每週多幾 MB，而且是發佈用的分支 |
| C. commit 到新的 logs 分支 | 永久保存，不影響 tw；多一條 CI 寫入的分支，要改 CLAUDE.md 的規則 |

## 設計

### `lct translate --log-dir DIR`

可省略；沒給時行為不變。給了的話：

- 每回合 claude 的 stdout（stream-json）邊跑邊寫進 `DIR/round-NN.jsonl`，stderr 寫進 `DIR/round-NN.stderr`。邊跑邊寫，是為了讓被逾時砍掉或 runner 被取消的回合也留得下已輸出的部分。檔案開不起來或寫入失敗只發警告，翻譯照常進行（log 不應該讓付了錢的翻譯失敗）
- `lct translate` 結束時，批次紀錄 `.log.jsonl` 先複製成 `DIR/batches.jsonl` 再刪除
- 結束時把這次的 Result（與 `.meta/translate.json` 相同內容）寫成 `DIR/result.json`
- `--not-run` 不寫 log

`internal/translate` 多一個選項 `Options.LogDir`；runOnce 用 `io.MultiWriter` 把 stdout 同時給 `streamWatch` 與檔案，stderr 同時給 `tail` 與檔案。

### pipeline

- 翻譯步驟加上 `--log-dir out/translate-log`
- 新步驟「Upload the translation log」：條件與「Keep the translations on tw」相同（`always()` 且這次有翻譯、CLI 有裝好），用 `actions/upload-artifact@v7` 上傳 `out/translate-log/` 與 `work/batches/`，名稱 `translate-log-<raw tag>-<run id>-<run attempt>`，`retention-days: 90`，`if-no-files-found: ignore`。上傳失敗不影響後面的建置與發佈（`continue-on-error: true`）
- 位置放在「Keep the translations on tw」之後，保留翻譯進度優先

### 文件

- README 的 CI 段落說明 artifact 內容，以及用 `gh run download <run id>` 下載

## 非目標

- 不永久保存、不 commit 到任何分支
- 不改 transcript 內容（不過濾、不摘要），也不在 `batch submit` 另外記錄每批的完整結果：transcript 已經有
- 不在審核 issue 裡連結 artifact
- 不保存 out 檔每一次重送前的版本：transcript 裡有模型對 out 檔的修改

## 留給實作者

- 測試：用假的 claude 指令（現有測試的做法）確認 round 檔內容與 stdout 相同、被砍掉的回合也有檔、`batches.jsonl` 與 `result.json` 有寫出、沒給 `--log-dir` 時不寫任何檔
