"""讓模型逐句比對劇情舊譯（Paratranz 匯入）與韓文，列出意思譯錯的句子。

由 .github/workflows/story-check.yml 執行，也可以在有 API key 的機器上跑：

    bin/lct search --json --full --file 'StoryData/*' --limit 1000000 > units.json
    python3 -I docs/research/scripts/story_check.py units.json OUT --units 3000 --max-usd 7

依 seed 抽出整個檔案，直到台詞（content）的舊譯達到 --units 句，每 --chunk 句
呼叫一次 claude CLI（沒有任何工具）。只列出問題，不改譯文。環境變數 LCT_MODEL
是模型，LCT_EFFORT 是 effort。輸出：

    OUT/findings.json    列出的句子（KR、JP、EN、現有譯文、錯誤說明、修正）
    OUT/checked.json     實際比對過的單位 key
    OUT/summary.json     句數、花費、token、沒完成的批次
    OUT/answers/NNN.json CLI 的原始輸出
"""
import argparse
import hashlib
import json
import os
import re
import subprocess
import tempfile
import threading
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

CONTEXT = 8  # 從檔案中間開始的批次，前面附幾句只供理解的前文
PROMPT = Path(__file__).resolve().parents[3] / "prompts" / "story-check.md"


def one_line(s):
    return (s or "").replace("\r", "").replace("\n", "\\n")


def checkable(u):
    """要比對的句子：舊譯，而且韓文不只是標點。"""
    return u["origin"] == "paratranz" and re.search("[가-힣]", u["kr"]) is not None


def sample(units, want, seed):
    """seed 決定檔案順序，取到舊譯滿 want 句為止；回傳 [(檔名, 該檔的台詞)]。"""
    files = {}
    for u in units:
        if u["field"] == "content" and u["zh"]:
            files.setdefault(u["key"].split("|")[0], []).append(u)
    picked, n = [], 0
    for f in sorted(files, key=lambda f: hashlib.sha256(f"{seed}|{f}".encode()).hexdigest()):
        old = sum(checkable(u) for u in files[f])
        if n >= want:
            break
        if old:
            picked.append((f, files[f]))
            n += old
    return picked


def chunks(picked, size):
    """切成每批最多 size 句舊譯；回傳 [(輸入文字, {編號: 單位})]。"""
    out, text, ids = [], [], {}
    for f, lines in picked:
        text.append(f"\n# {f}")
        for i, u in enumerate(lines):
            check = checkable(u)
            if check and len(ids) == size:
                out.append(("\n".join(text), ids))
                text, ids = [f"# {f}"], {}
                for c in lines[max(0, i - CONTEXT):i]:
                    text.append(entry("前文", c))
            if check:
                ids[len(ids) + 1] = u
            text.append(entry(len(ids) if check else "前文", u))
    if ids:
        out.append(("\n".join(text), ids))
    return out


def entry(n, u):
    rows = [f"[{n}] {one_line(u['speaker'])}".rstrip(), "KR " + one_line(u["kr"])]
    rows += [f"{k.upper()} {one_line(u[k])}" for k in ("jp", "en") if u.get(k)]
    return "\n".join(rows + ["ZH " + one_line(u["zh"])])


def parse(answer, ids):
    """取出答案裡的 JSON 陣列；編號不存在或缺欄位的項目不算數，丟出 ValueError。"""
    items = json.loads(answer[answer.index("["):answer.rindex("]") + 1])
    for it in items:
        if it["n"] not in ids or it["level"] not in ("clear", "minor") or not it["why"] or not it["fix"]:
            raise ValueError(f"項目不合格式：{it}")
        it["type"] = str(it.get("type", ""))
    return items


class Budget:
    """每次呼叫先保留 per_call，保留不到就等別的呼叫結束；都結束了還不夠就停。"""

    def __init__(self, limit, per_call):
        self.limit, self.per_call = limit, per_call
        self.spent, self.running = 0.0, 0
        self.cond = threading.Condition()

    def start(self):
        with self.cond:
            while self.spent + (self.running + 1) * self.per_call > self.limit:
                if not self.running:
                    return False
                self.cond.wait()
            self.running += 1
            return True

    def end(self, cost):
        with self.cond:
            self.running -= 1
            self.spent += cost
            self.cond.notify_all()


def ask(text, budget, cwd):
    """呼叫一次 CLI；回傳 (原始結果, 錯誤訊息)。"""
    env = {**os.environ, "CLAUDE_CODE_MAX_OUTPUT_TOKENS": "32000"}
    cmd = ["claude", "-p", "--output-format", "json", "--tools", "", "--strict-mcp-config",
           "--disable-slash-commands", "--no-session-persistence", "--max-turns", "2",
           "--max-budget-usd", str(budget.per_call), "--system-prompt", PROMPT.read_text("utf-8"),
           "--model", os.environ["LCT_MODEL"], "--effort", os.environ.get("LCT_EFFORT") or "high"]
    try:
        p = subprocess.run(cmd, input=text, capture_output=True, text=True, encoding="utf-8",
                           cwd=cwd, env=env, timeout=1200)
    except subprocess.TimeoutExpired:
        # 花費不明：當作用完保留的額度。
        return {"total_cost_usd": budget.per_call}, "超過 20 分鐘"
    try:
        res = json.loads(p.stdout)
    except ValueError:
        return {"total_cost_usd": budget.per_call}, f"exit {p.returncode}：{(p.stderr or p.stdout)[-500:]}"
    if p.returncode or res.get("is_error") or res.get("subtype") != "success":
        return res, f"exit {p.returncode}：{res.get('subtype')} {str(res.get('result', ''))[:300]}"
    return res, None


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("units_json")
    ap.add_argument("out", type=Path)
    ap.add_argument("--units", type=int, default=3000)
    ap.add_argument("--seed", default="20261231")
    ap.add_argument("--chunk", type=int, default=150)
    ap.add_argument("--max-usd", type=float, default=7)
    ap.add_argument("--per-call-usd", type=float, default=1)
    ap.add_argument("--jobs", type=int, default=4)
    ap.add_argument("--dry-run", action="store_true", help="只寫出每批的輸入，不呼叫模型")
    a = ap.parse_args()

    picked = sample(json.loads(Path(a.units_json).read_text("utf-8")), a.units, a.seed)
    parts = chunks(picked, a.chunk)
    (a.out / "answers").mkdir(parents=True, exist_ok=True)
    if a.dry_run:
        for i, (text, _) in enumerate(parts):
            (a.out / f"input-{i:03}.txt").write_text(text, "utf-8")
        print(f"{len(picked)} 個檔案、{sum(len(ids) for _, ids in parts)} 句、{len(parts)} 批")
        return 0

    budget = Budget(a.max_usd, a.per_call_usd)
    results = [None] * len(parts)

    def run(i, cwd):
        text, ids = parts[i]
        if not budget.start():
            results[i] = ([], "預算用完，沒有執行", {})
            return
        res, err = {"total_cost_usd": budget.per_call}, "程式中斷"
        try:
            res, err = ask(text, budget, cwd)
        finally:
            budget.end(res.get("total_cost_usd") or 0)
        items = []
        if not err:
            try:
                items = parse(res["result"], ids)
            except (ValueError, KeyError, TypeError) as e:
                err = f"答案不合格式：{e}"
        (a.out / "answers" / f"{i:03}.json").write_text(json.dumps(res, ensure_ascii=False, indent=1), "utf-8")
        results[i] = (items, err, res.get("usage") or {})
        print(f"批次 {i + 1}/{len(parts)}：{err or f'{len(items)} 項'}，累計 US${budget.spent:.2f}", flush=True)

    # 空的工作目錄：CLI 不會讀到 repo 的設定與說明檔。
    with tempfile.TemporaryDirectory() as cwd, ThreadPoolExecutor(a.jobs) as pool:
        list(pool.map(lambda i: run(i, cwd), range(len(parts))))

    findings, checked, failed, tokens = [], [], {}, {}
    for i, (items, err, usage) in enumerate(results):
        ids = parts[i][1]
        for k, v in usage.items():
            if k.endswith("_tokens") and isinstance(v, int):
                tokens[k] = tokens.get(k, 0) + v
        if err:
            failed[f"{i:03}"] = err
            continue
        checked += [u["key"] for u in ids.values()]
        for it in items:
            u = ids[it["n"]]
            findings.append({k: u.get(k, "") for k in ("key", "speaker", "kr", "jp", "en", "zh")}
                            | {k: it[k] for k in ("level", "type", "why", "fix")})
    summary = {"seed": a.seed, "files": len(picked), "units": len(checked),
               "clear": sum(f["level"] == "clear" for f in findings),
               "minor": sum(f["level"] == "minor" for f in findings),
               "cost_usd": round(budget.spent, 4), "tokens": tokens,
               "chunks": len(parts), "failed": failed}
    for name, data in (("findings", findings), ("checked", checked), ("summary", summary)):
        (a.out / f"{name}.json").write_text(json.dumps(data, ensure_ascii=False, indent=1) + "\n", "utf-8")
    print(json.dumps(summary, ensure_ascii=False, indent=1))
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
