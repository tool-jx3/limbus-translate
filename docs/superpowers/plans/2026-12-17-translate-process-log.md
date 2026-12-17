# 保存翻譯過程的 log 實作計畫

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `lct translate --log-dir DIR` 保存每回合的 transcript、批次紀錄與 Result，pipeline 把它們連同 `work/batches/` 上傳成 Actions artifact。

**Architecture:** `internal/translate` 在 `runOnce` 把 claude 的 stdout／stderr 同時寫進 `DIR/round-NN.jsonl`、`DIR/round-NN.stderr`；`cmd/lct` 的 `lct translate` 結束時把批次紀錄複製成 `DIR/batches.jsonl`、Result 寫成 `DIR/result.json`；`pipeline.yml` 加一個 `actions/upload-artifact@v7` 步驟。

**Tech Stack:** Go（標準函式庫）、GitHub Actions

**Spec:** `docs/superpowers/specs/2026-12-17-translate-process-log-design.md`

## Global Constraints

- `--log-dir` 可省略；沒給時行為與檔案輸出完全不變
- 寫 log 失敗只警告（寫到 Options.Log／stderr），不讓翻譯失敗、不改 Result
- 檔名：`round-NN.jsonl`、`round-NN.stderr`（NN 兩位數，`%02d`）、`batches.jsonl`、`result.json`
- artifact：`actions/upload-artifact@v7`，名稱 `translate-log-<raw tag>-<run id>-<run attempt>`，`retention-days: 90`，`if-no-files-found: ignore`，`continue-on-error: true`，路徑 `out/translate-log/` 與 `work/batches/`
- 上傳步驟放在「Keep the translations on tw」之後，`if` 與它相同
- `--not-run` 不寫 log
- 提交前 `go vet ./... && go test ./...`

## Review Focus

- 被逾時砍掉的回合：已串流的行要留在 round 檔（Task 1 `TestRunKeepsTheStreamOfAKilledRun`）
- `--log-dir` 是無法建立的路徑：翻譯照常完成，log 有警告（Task 1 `TestRunGoesOnWhenTheLogCannotBeWritten`）
- 相對路徑的 `--log-dir`：以使用者的工作目錄為準，不是 claude 的（Task 2 轉成絕對路徑；測試用相對路徑）
- 舊的批次紀錄（上次留下的）不進 `batches.jsonl`（Task 2 測試寫入一行舊紀錄並確認沒有它）
- workflow contract：新 action 要在允許清單（Task 3）

---

### Task 1: `internal/translate` 寫每回合的 stdout／stderr

**Files:**
- Modify: `internal/translate/translate.go`
- Test: `internal/translate/translate_test.go`

**Interfaces:**
- Produces: `Options.LogDir string`（空字串＝不寫）；檔名 `round-%02d.jsonl`、`round-%02d.stderr`

- [ ] **Step 1: 寫失敗的測試**

```go
// 每回合的 stdout 原樣寫進 round-NN.jsonl，stderr 寫進 round-NN.stderr；目錄不存在時會建立
func TestRunWritesTheOutputOfEachRun(t *testing.T) {
	f := newFake(t, 2, 1)
	t.Setenv("FAKE_STDERR", "warn")
	opt := f.opts()
	opt.LogDir = filepath.Join(t.TempDir(), "log")
	res := mustRun(t, opt)
	// res.Runs == 2
	// round-01.jsonl、round-02.jsonl 內容 == okOut + "\n"
	// round-01.stderr == "warn\n"
}

// 逾時被砍的回合，已串流的行也留在檔裡
func TestRunKeepsTheStreamOfAKilledRun(t *testing.T) {
	f := newFake(t, 1, 1)
	t.Setenv("FAKE_TURNS", "2")
	t.Setenv("FAKE_STOP", filepath.Join(t.TempDir(), "never"))
	t.Setenv("FAKE_WAIT", "5")
	opt := f.opts()
	opt.RunTimeout = 500 * time.Millisecond
	opt.LogDir = t.TempDir()
	res := mustRun(t, opt)
	// res.Stopped == StopError
	// round-01.jsonl == 兩行 {"type":"assistant","message":{"content":[]}}
}

// LogDir 建不起來：照常翻完，log 有一行 "round 1: the log of the run: ..."
func TestRunGoesOnWhenTheLogCannotBeWritten(t *testing.T) {
	f := newFake(t, 1, 1)
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o644)
	opt := f.opts()
	opt.LogDir = filepath.Join(file, "log")
	res := mustRun(t, opt)
	// res.Stopped == StopDone && near(res.CostUSD, 0.1)
	// f.log 含 "round 1: the log of the run:"
}
```

- [ ] **Step 2: 跑測試確認失敗**

Run: `go test ./internal/translate -run 'TestRunWritesTheOutputOfEachRun|TestRunKeepsTheStreamOfAKilledRun|TestRunGoesOnWhenTheLogCannotBeWritten'`
Expected: 編譯失敗（`opt.LogDir` 不存在）

- [ ] **Step 3: 實作**

`Options.LogDir`（附註解）。`runOnce` 在 Start 前呼叫 `openRunLog(dir string, round int) (stdout, stderr *runLog, err error)`：`MkdirAll` 後建立兩個檔。`runLog` 包 `*os.File`，`Write` 永遠回傳 `len(p), nil` 並記下第一個錯誤，讓 `io.MultiWriter` 不會因 log 中斷 claude 的輸出；`close()` 回傳第一個錯誤或 Close 的錯誤。開檔或寫入／關檔錯誤都寫成 `round %d: the log of the run: %v` 到 log。`cmd.Stdout = io.MultiWriter(stdout watch, runLog)`，stderr 同理（`tail`）。

- [ ] **Step 4: 跑測試確認通過**

Run: `go test ./internal/translate`
Expected: PASS

- [ ] **Step 5: Commit**

---

### Task 2: `lct translate --log-dir`

**Files:**
- Modify: `cmd/lct/translate.go`、`cmd/lct/batchlog.go`
- Test: `cmd/lct/translate_test.go`

**Interfaces:**
- Consumes: `translate.Options.LogDir`
- Produces: `(*batchWatch).close(keepAs string)`：`keepAs` 非空時先把紀錄複製到該路徑再刪除；`--log-dir` 轉成絕對路徑

- [ ] **Step 1: 寫失敗的測試**

```go
func TestTranslateKeepsTheLogInLogDir(t *testing.T) {
	root, _, script := translateRepo(t)
	writeTestFile(t, root, batchLogFile, `{"event":"next","batch":"20261101T000000-00000000","file":"Old.json","units":9}`+"\n")
	t.Setenv("FAKE_EMPTY", filepath.Join(root, ".work", "tw", ".meta", "pending.jsonl"))
	t.Setenv("FAKE_LOG", `{"event":"next","batch":"20261105T044010-5e6f7a8b","file":"Passives.json","units":31}`)
	code, stdout, stderr := lct(t, translateArgs(script, "--log-dir", "out/translate-log")...)
	// code == 0
	// out/translate-log/round-01.jsonl == FAKE_OUT + "\n"
	// out/translate-log/batches.jsonl == FAKE_LOG + "\n"（沒有 20261101T000000-00000000）
	// out/translate-log/result.json 解出的 translate.Result == readTranslateJSON 的
	// batchLogFile 已刪除
}
```

另在 `TestTranslateNotRun` 加上 `--log-dir` 時不建立該目錄的檢查（若 `--not-run` 與其他旗標並用會被拒，就只驗證不帶時行為不變，略過此項）。

- [ ] **Step 2: 跑測試確認失敗**

Run: `go test ./cmd/lct -run TestTranslateKeepsTheLogInLogDir`
Expected: FAIL（unknown flag `-log-dir`）

- [ ] **Step 3: 實作**

旗標 `--log-dir`，Usage 補一句。非空時 `filepath.Abs`，傳給 `translate.Options.LogDir`；`defer watch.close(keepAs)`，`keepAs` 為 `DIR/batches.jsonl`（DIR 空時傳 ""）。`storeTranslation` 之後把 res 以與 `WriteMetaJSON` 相同格式（兩格縮排、不 escape HTML、結尾換行）寫成 `DIR/result.json`，失敗只警告到 stderr。複製失敗只警告。

- [ ] **Step 4: 跑測試確認通過**

Run: `go test ./cmd/lct -run 'TestTranslate|TestBatchWatch'`
Expected: PASS

- [ ] **Step 5: Commit**

---

### Task 3: pipeline 上傳 artifact、README

**Files:**
- Modify: `.github/workflows/pipeline.yml`、`cmd/lct/contract_test.go`（`workflowActions` 加 `actions/upload-artifact@v7`）、`README.md`

- [ ] **Step 1:** `workflowActions` 加入 `actions/upload-artifact@v7`，pipeline 先不改，跑 `go test ./cmd/lct -run TestWorkflow` 應通過（只是放寬）
- [ ] **Step 2:** 翻譯步驟加 `--log-dir out/translate-log`；在「Keep the translations on tw」後加步驟「Upload the translation log」（值見 Global Constraints，名稱用 `steps.decide.outputs.raw_tag`、`github.run_id`、`github.run_attempt`），附註解說明內容與 90 天
- [ ] **Step 3:** README「GitHub Actions 設定」翻譯段落加一項：artifact 的內容（`round-NN.jsonl`、`.stderr`、`batches.jsonl`、`result.json`、`work/batches/`）、保存 90 天、公開 repo 登入就能下載、`gh run download <run id>` 下載
- [ ] **Step 4:** `go vet ./... && go test ./...` 全部通過
- [ ] **Step 5: Commit**
