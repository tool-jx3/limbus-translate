#!/usr/bin/env python3
"""KR 技能文字裡沒寫名稱的數字，是第一個數字還是回數（12-buff-quantities.md 第 6 節第 4 項）。

  python3 -I barenumbers.py <靜態資料 JSON 資料夾> <raw 資料夾> <data/buff-quantities.tsv> <輸出.json>

逐段對到靜態資料的個別效果：
  - KR_Skills*.json 的 dataList[i]（id）對到靜態資料裡同 id、有 skillData 的物件；
  - levelList[k]（level L）對到 gaksungLevel 等於 L 的 skillData，沒有就取小於 L 的最大一個；
    skillData 缺 abilityScriptList 或 coinList 時沿用前一個等級的；
  - levelList[k].desc 對到該 skillData 的 abilityScriptList，coinlist[c] 的 coindescs 對到 coinList[c]
    的 abilityScriptList。
在這段文字裡找「[X] N 부여／얻음／증가」（沒有 위력／횟수）與「[X] 위력 N」「[X] 횟수 N」等明寫的
數字，和這段對到的效果裡給 X 的 buffData（條件式效果另含 conditionalData.resultBuffData）比對：N 等於 stack 或 value（或腳本名結尾 _X_N_0 的
N）算「第一個數字」，等於 turn（或 _X_0_N）算「回數」。明寫的數字用來檢查對應本身對不對。
印出各類次數；例子寫進輸出 JSON。
"""
import collections
import glob
import json
import os
import re
import sys

GIVE = r"(?:부여|얻음|증가|을 얻|를 얻|을 부여|를 부여)"


def load(path):
    try:
        with open(path, encoding="utf-8-sig") as f:
            return json.load(f)
    except (OSError, ValueError):
        return None


def skills(static):
    """id → skillData 的清單（依 gaksungLevel），每個等級補上沿用的欄位。"""
    out = {}

    def walk(node):
        if isinstance(node, dict):
            if "skillData" in node and "id" in node and isinstance(node["skillData"], list):
                levels, prev = [], {}
                for sd in sorted(node["skillData"], key=lambda d: d.get("gaksungLevel") or 0):
                    cur = dict(prev)
                    cur.update(sd)
                    levels.append(cur)
                    prev = cur
                out.setdefault(node["id"], levels)
            for value in node.values():
                walk(value)
        elif isinstance(node, list):
            for value in node:
                walk(value)

    for path in glob.glob(os.path.join(static, "*.json")):
        if "skill" in os.path.basename(path):
            walk(load(path))
    return out


def at_level(levels, level):
    best = None
    for sd in levels:
        g = sd.get("gaksungLevel") or 1
        if g <= (level or 1):
            best = sd
    return best or (levels[0] if levels else None)


def gives(scripts):
    """一串 abilityScriptList 給各狀態的 (stack, turn, value, 腳本名)。"""
    out = collections.defaultdict(list)
    for a in scripts or []:
        cond = a.get("conditionalData") if isinstance(a.get("conditionalData"), dict) else {}
        # 條件式效果（CoinAbility_ConditionalBuff）條件成立時改給 resultBuffData
        for b in (a.get("buffData"), cond.get("resultBuffData")):
            if isinstance(b, dict) and b.get("buffKeyword"):
                out[b["buffKeyword"]].append((str(b.get("stack")), str(b.get("turn")), str(b.get("value")), a.get("scriptName", "")))
    return out


def judge(buff, n, pairs):
    first = any(n in (s, v) or re.search(r"_" + buff + r"_" + n + r"_0$", name) for s, t, v, name in pairs)
    count = any(n == t or re.search(r"_" + buff + r"_0_" + n + r"$", name) for s, t, v, name in pairs)
    if first and count:
        return "兩者都等於"
    if first or count:
        return "第一個數字" if first else "回數"
    # 數字對不上（等級、版本不同等）：看這段給 X 的效果只動哪一個欄位
    nz = lambda x: x not in ("0", "None", "")
    if all(nz(s) and not nz(t) for s, t, v, name in pairs):
        return "數字不同，只給第一個數字"
    if all(nz(t) and not nz(s) for s, t, v, name in pairs):
        return "數字不同，只給回數"
    return "都不等於"


def main():
    static, raw, tsv, out_path = sys.argv[1:5]
    cls = {}
    with open(tsv, encoding="utf-8") as f:
        next(f)
        for line in f:
            c = line.rstrip("\n").split("\t")
            cls[c[0]] = c[4]
    data = skills(static)
    bare = re.compile(r"\[(\w+)\]\s*(?:<[^>]+>)?(\d+)(?:</[^>]+>)?\s*" + GIVE)
    named = re.compile(r"\[(\w+)\]\s*(위력|횟수)\s*(?:<[^>]+>)?(\d+)")
    totals, examples = collections.Counter(), collections.defaultdict(list)
    for path in sorted(glob.glob(os.path.join(raw, "kr", "KR_Skills*.json"))):
        doc = load(path)
        if not isinstance(doc, dict):
            continue
        name = os.path.basename(path)[3:]
        for i, entry in enumerate(doc.get("dataList", [])):
            if not isinstance(entry, dict):
                continue
            levels = data.get(entry.get("id"))
            for k, lv in enumerate(entry.get("levelList", []) or []):
                sd = at_level(levels, lv.get("level")) if levels else None
                parts = [("/dataList/%d/levelList/%d/desc" % (i, k), lv.get("desc", ""), (sd or {}).get("abilityScriptList"))]
                coins = (sd or {}).get("coinList") or []
                for c, coin in enumerate(lv.get("coinlist", []) or []):
                    scripts = coins[c].get("abilityScriptList") if c < len(coins) else None
                    for d, cd in enumerate(coin.get("coindescs", []) or []):
                        parts.append(("/dataList/%d/levelList/%d/coinlist/%d/coindescs/%d/desc" % (i, k, c, d), cd.get("desc", ""), scripts))
                for pointer, text, scripts in parts:
                    if not isinstance(text, str):
                        continue
                    g = gives(scripts)
                    found = [(m, "沒寫名稱") for m in bare.finditer(text)] + [(m, m.group(2)) for m in named.finditer(text)]
                    for m, how in found:
                        buff = m.group(1)
                        n = m.group(2) if how == "沒寫名稱" else m.group(3)
                        group = cls.get(buff)
                        if group is None:
                            continue
                        if sd is None:
                            verdict = "沒有靜態資料"
                        elif not g.get(buff):
                            verdict = "這段沒有給它的 buffData"
                        else:
                            verdict = judge(buff, n, g[buff])
                        key = (how, group, verdict)
                        totals[key] += 1
                        if len(examples[key]) < 200:
                            a, b = max(0, m.start() - 20), min(len(text), m.end() + 15)
                            examples[key].append([name + "|" + pointer, entry.get("id"), text[a:b].replace("\n", "⏎"), g.get(buff, [])[:4]])
    for key, n in sorted(totals.items()):
        print(n, *key, sep="\t")
    with open(out_path, "w", encoding="utf-8") as f:
        json.dump({"|".join(k): v for k, v in examples.items()}, f, ensure_ascii=False, indent=0)


if __name__ == "__main__":
    main()
