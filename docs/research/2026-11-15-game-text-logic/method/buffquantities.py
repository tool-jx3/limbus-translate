#!/usr/bin/env python3
"""狀態的詳細框顯示「強度／層數」與「回數」的分類（12-buff-quantities.md）。

  python3 -I buffquantities.py classify <靜態資料 JSON 資料夾> <raw 資料夾> <輸出.tsv>
      逐個狀態 id 判斷詳細框顯示什麼，寫成 TSV（data/buff-quantities.tsv 的格式），並印出各類的個數。
  python3 -I buffquantities.py conflicts <分類.tsv> <raw 資料夾> <譯文資料夾> <輸出.tsv>
      找出 KR／JP／EN／譯文裡，量詞與分類不合的地方（例如「只有層數」的狀態寫了「回」），印出統計。
  python3 -I buffquantities.py check <靜態資料 JSON 資料夾> <raw 資料夾> <譯文資料夾> <狀態 id,…>
      逐處核對譯文裡這些狀態的數字：技能等有 buffData 的，「N級 [X] 強度」「N層 [X]」要等於某個 stack、
      「N回 [X]」要等於某個 turn。印出不相符與沒有 buffData 可比的地方，和各類的次數。

靜態資料 JSON 資料夾是 staticdata.py unpack 解出來的；raw 資料夾是 raw 分支（含 kr/、en/、jp/）；
譯文資料夾是 tw 分支的 LimbusCompany_Data/Lang/zh-TW。

規則（UnitInformationBuffDetailBox.SetData，2026-11-26 版 0x12AF680）：
  第一列：狀態的 categoryKeywordList 含 SIN → BattleUIText 的 power（強度），否則 stack（層數）。
  第二列：狀態的 buffClass 繼承自 CountableBuff 才顯示 ability_turn（回數）。
COUNTABLE 是 CountableBuff 與它的子類別，照 2026-11-26 版的型別宣告列出；遊戲改版後要重新核對
（decls 裡 `: CountableBuff` 與它的子類別）。不在清單裡的類別一律當作不可計回數。
"""
import collections
import glob
import json
import os
import re
import sys

COUNTABLE = {
    "CountableBuff", "CountableBuffNoRefreshTurn", "CountableBuffWithCustomDescParams",
    "SinBuff", "ChargeSinBuff", "VariableSinBuff", "CollapsableSinBuff", "UsedTurnReportSinBuff",
    "SinkingWhite", "TimeRentalTwo", "TimeRentalTwoPersonality", "TimeSuspend",
}
HEADER = ["id", "buffClass", "countable", "sin", "shows", "maxStack", "maxTurn", "categories", "kr_file"]


def read(path):
    try:
        with open(path, encoding="utf-8-sig") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def static_buffs(folder):
    """靜態資料裡的每個狀態：有 id 與 buffClass 的物件（含恐慌狀態的 buffA／buffB），同 id 取第一個。"""
    out = {}

    def walk(node):
        if isinstance(node, dict):
            if isinstance(node.get("buffClass"), str) and "id" in node:
                out.setdefault(str(node["id"]), node)
            for key, value in node.items():
                if key == "list" and "buffClass" in node:
                    continue  # 狀態自己的能力清單
                walk(value)
        elif isinstance(node, list):
            for value in node:
                walk(value)

    for path in sorted(glob.glob(os.path.join(folder, "*.json"))):
        walk(read(path))
    return out


def kr_buff_files(raw):
    """KR 的 Bufs*.json 裡每個 id 所在的檔名。"""
    out = {}
    for path in sorted(glob.glob(os.path.join(raw, "kr", "KR_Bufs*.json"))):
        doc = read(path) or {}
        for entry in doc.get("dataList", []):
            if isinstance(entry, dict) and "id" in entry:
                out.setdefault(str(entry["id"]), os.path.basename(path)[3:])
    return out


def cmd_classify(static_dir, raw, out_path):
    buffs, kr = static_buffs(static_dir), kr_buff_files(raw)
    counts = collections.Counter()
    rows = []
    for buff_id in sorted(set(buffs) | set(kr)):
        e = buffs.get(buff_id)
        if e is None:
            row = [buff_id, "", "", "", "unknown", "", "", "", kr.get(buff_id, "")]
        else:
            cats = e.get("categoryKeywordList") or []
            sin, countable = "SIN" in cats, e["buffClass"] in COUNTABLE
            shows = ("Potency" if sin else "Stack") + ("+Count" if countable else "")
            row = [buff_id, e["buffClass"], str(countable).lower(), str(sin).lower(), shows,
                   str(e.get("maxStack", "")), str(e.get("maxTurn", "")), ",".join(cats), kr.get(buff_id, "")]
        counts[row[4]] += 1
        rows.append(row)
    with open(out_path, "w", encoding="utf-8") as f:
        f.write("\t".join(HEADER) + "\n")
        for row in rows:
            f.write("\t".join(row) + "\n")
    for shows, n in counts.most_common():
        print(n, shows)
    print("共", len(rows), "個 id；靜態資料", len(buffs), "個，KR 的 Bufs*", len(kr), "個")


ID = r"\[([A-Za-z0-9_]+)\]"
# 各語言把數字指名為強度、回數、層數的寫法
PATTERNS = {
    "kr": {"potency": ID + r"\s*위력", "count": ID + r"\s*횟수", "stack": ID + r"\s*(?:스택|중첩 수|층)"},
    "jp": {"potency": ID + r"\s*威力", "count": ID + r"\s*回数", "stack": ID + r"\s*(?:スタック|層)"},
    "en": {"potency": ID + r"\s*Potency", "count": ID + r"\s*Count", "stack": ID + r"\s*Stacks?\b"},
    "tw": {"potency": r"(?:\d+|</style>)\s*級\s*" + ID + "|" + ID + r"\s*強度",
           "count": r"(?:\d+|</style>)\s*回\s*" + ID + "|" + ID + r"\s*回數",
           "stack": r"(?:\d+|</style>)\s*層\s*" + ID + "|" + ID + r"\s*層數"},
}
# 和分類不合的組合：寫法 → 不該出現的類（P=強度＋回數、SC=層數＋回數、S=只有層數）
WRONG = {"count": {"S"}, "potency": {"S", "SC"}, "stack": {"P"}}


def strings(node, path=()):
    if isinstance(node, dict):
        for key, value in node.items():
            yield from strings(value, path + (key,))
    elif isinstance(node, list):
        for i, value in enumerate(node):
            yield from strings(value, path + (str(i),))
    elif isinstance(node, str):
        yield "/".join(path), node


def cmd_conflicts(tsv, raw, tw, out_path):
    group = {}
    with open(tsv, encoding="utf-8") as f:
        next(f)
        for line in f:
            cols = line.rstrip("\n").split("\t")
            group[cols[0]] = {"Potency+Count": "P", "Stack+Count": "SC", "Stack": "S"}.get(cols[4])
    folders = {"kr": os.path.join(raw, "kr"), "jp": os.path.join(raw, "jp"), "en": os.path.join(raw, "en"), "tw": tw}
    totals, found = collections.Counter(), []
    for lang, folder in folders.items():
        rx = {kind: re.compile(p) for kind, p in PATTERNS[lang].items()}
        for path in sorted(glob.glob(os.path.join(folder, "**", "*.json"), recursive=True)):
            doc = read(path)
            if not isinstance(doc, dict):
                continue
            name = os.path.relpath(path, folder)
            for i, entry in enumerate(doc.get("dataList", [])):
                for pointer, text in strings(entry):
                    for kind, r in rx.items():
                        for m in r.finditer(text):
                            buff_id = next((g for g in m.groups() if g), None)
                            g = group.get(buff_id)
                            if g is None:
                                continue
                            totals[(lang, kind, g)] += 1
                            if g in WRONG[kind]:
                                a, b = max(0, m.start() - 25), min(len(text), m.end() + 25)
                                found.append([lang, kind, g, buff_id, name, "/dataList/%d/%s" % (i, pointer),
                                              text[a:b].replace("\n", "⏎").replace("\t", " ")])
    with open(out_path, "w", encoding="utf-8") as f:
        f.write("lang\twording\tgroup\tid\tfile\tpointer\tcontext\n")
        for row in found:
            f.write("\t".join(row) + "\n")
    print("寫法的次數（P=強度＋回數、SC=層數＋回數、S=只有層數）")
    for lang in folders:
        for kind in ("potency", "count", "stack"):
            row = {g: totals[(lang, kind, g)] for g in ("P", "SC", "S")}
            if any(row.values()):
                print(" ", lang, kind, row)
    print("和分類不合：", len(found), "處", dict(collections.Counter((r[0], r[1], r[2]) for r in found)))


def static_scripts(folder, ids):
    """靜態資料裡每個技能、被動等（有 id 的物件），給這些狀態的 (狀態, stack, turn, value)。"""
    out = collections.defaultdict(list)

    def scripts(node, acc):
        if isinstance(node, dict):
            data = node.get("buffData")
            if "scriptName" in node and isinstance(data, dict) and data.get("buffKeyword") in ids:
                acc.append((data["buffKeyword"], str(data.get("stack")), str(data.get("turn")), data.get("value")))
            for value in node.values():
                scripts(value, acc)
        elif isinstance(node, list):
            for value in node:
                scripts(value, acc)

    def entities(node, kind):
        if isinstance(node, dict):
            if isinstance(node.get("id"), (int, str)) and ("skillData" in node or kind == "passive"):
                acc = []
                scripts(node, acc)
                if acc:
                    out[(kind, node["id"])] += acc
            for value in node.values():
                entities(value, kind)
        elif isinstance(node, list):
            for value in node:
                entities(value, kind)

    for path in glob.glob(os.path.join(folder, "*.json")):
        name = os.path.basename(path)
        entities(read(path), "skill" if "skill" in name else "passive" if "passive" in name else "")
    return out


def at(node, pointer):
    for tok in pointer.split("/")[1:]:
        if node is None:
            return None
        node = node[int(tok)] if isinstance(node, list) else node.get(tok)
    return node


def cmd_check(static_dir, raw, tw, id_list):
    ids = set(id_list.split(","))
    given = static_scripts(static_dir, ids)
    alt = "|".join(sorted(ids))
    rx = re.compile(r"(\d+)\s*(級|回|層)\s*\[(" + alt + r")\]|\[(" + alt + r")\]\s*(強度|回數|層數)")
    totals = collections.Counter()
    for path in sorted(glob.glob(os.path.join(tw, "**", "*.json"), recursive=True)):
        name = os.path.relpath(path, tw)
        base = os.path.basename(name)
        if base.startswith(("Bufs", "BattleKeywords")):
            continue
        doc = read(path)
        kr = read(os.path.join(raw, "kr", os.path.dirname(name), "KR_" + base))
        if not isinstance(doc, dict) or not isinstance(kr, dict):
            continue
        kind = "skill" if base.startswith("Skills") else "passive" if base.startswith("Passive") else ""
        for pointer, text in strings(doc):
            for m in rx.finditer(text):
                buff, word = m.group(3) or m.group(4), m.group(2) or {"強度": "級", "回數": "回", "層數": "層"}[m.group(5)]
                index = re.match(r"(\d+)/", pointer[len("dataList/"):] + "/") if pointer.startswith("dataList/") else None
                entry = at(kr, "/dataList/" + index.group(1)) if index else None
                pairs = [g for g in given.get((kind, entry.get("id") if isinstance(entry, dict) else None), []) if g[0] == buff]
                if not pairs or m.group(1) is None:
                    verdict = "無數字或無 buffData"
                else:
                    n = m.group(1)
                    if word == "回":
                        ok = any(t == n for _, _, t, _ in pairs)
                    else:
                        ok = any(s == n or str(v) == n for _, s, _, v in pairs)
                    verdict = "相符" if ok else "不符"
                totals[(buff, word, verdict)] += 1
                if verdict != "相符":
                    print(verdict, name + "|/" + pointer, buff, (m.group(1) or "") + word, pairs[:4], sep="\t")
    for key, n in sorted(totals.items()):
        print(n, *key)


def main():
    args = sys.argv[1:]
    if len(args) == 4 and args[0] == "classify":
        cmd_classify(*args[1:])
    elif len(args) == 5 and args[0] == "conflicts":
        cmd_conflicts(*args[1:])
    elif len(args) == 5 and args[0] == "check":
        cmd_check(*args[1:])
    else:
        sys.exit(__doc__)


if __name__ == "__main__":
    main()
