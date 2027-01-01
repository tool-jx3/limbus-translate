#!/usr/bin/env python3
"""誰讀某一張文字表。

  RE_WORK=… python3 -I fieldreaders.py <TextDataSet 的欄位名稱>…     例：_itemList SynergyKeywordList UiSkinList

`who.py` 只找得到直接呼叫；讀文字表的 getter 幾乎都被編譯器內嵌，查不到呼叫者。這支腳本改找機器碼：
「從 [暫存器＋欄位位移] 取出一張表，接著呼叫 JsonDataList 的共用 GetData」。位移從 decls/ 的宣告讀；
GetData(int) 的位址從 ItemStaticData.GetItemName（一定會讀 _itemList）取得，以字串為 id 的多載緊接在它後面，所以改版後不必修改。

限制：同一個位移也可能是別的類別的欄位，結果要看方法名稱判斷；後面 0x120 bytes 內沒有呼叫 GetData 的不列。
"""
import os
import re
import struct
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))  # -I 模式不會自動加入腳本所在目錄

import numpy as np
from iced_x86 import Decoder, Mnemonic

from re_common import DECLS, PE, Owners, load_calls

WINDOW = 0x120
OVERLOADS = 0x200


def field_offsets():
    text = open(os.path.join(DECLS, "Assembly-CSharp", "TextDataSet.cs"), encoding="utf-8").read()
    body = text[: text.index("class RomoteLocalizeFileList")]
    out = {}
    for name, off in re.findall(r"JsonDataList<\w+> (\w+); // (0x[0-9a-f]+)", body):
        out[name] = out[name.replace("__field_", "")] = int(off, 16)
    return out


def loads(pe, offset):
    """所有 `mov r64, [r64+offset]` 的 RVA。"""
    for _, va, _, ro, rs in pe.code_sections():
        a = np.frombuffer(pe.d[ro : ro + rs], dtype=np.uint8)
        disp, mod = (struct.pack("<I", offset), 0x80) if offset > 0x7F else (bytes([offset]), 0x40)
        end = len(a) - 3 - len(disp)
        m = ((a[:end] & 0xF8) == 0x48) & (a[1 : end + 1] == 0x8B) & ((a[2 : end + 2] & 0xC0) == mod)
        for i, b in enumerate(disp):
            m &= a[3 + i : end + 3 + i] == b
        for p in np.nonzero(m)[0]:
            yield int(p) + va


def calls_after(pe, rva, n=WINDOW):
    for ins in Decoder(64, bytes(pe.read(rva, n)), ip=pe.base + rva):
        if ins.mnemonic == Mnemonic.CALL and ins.near_branch_target:
            yield ins.near_branch_target - pe.base
        elif ins.mnemonic == Mnemonic.INT3:
            return


def main():
    if len(sys.argv) < 2:
        sys.exit(__doc__)
    offsets = field_offsets()
    unknown = [n for n in sys.argv[1:] if n not in offsets]
    if unknown:
        sys.exit("TextDataSet 沒有這些欄位：%s\n有的是：%s" % (unknown, " ".join(sorted(offsets))))
    pe = PE()
    names, _, _ = load_calls(pe)
    own = Owners(names)
    probe = next(a for a, ns in names.items() if "ItemStaticData.GetItemName()" in ns)
    get_data = next(next(calls_after(pe, p)) for p in loads(pe, offsets["_itemList"]) if own.start(p) == probe)
    print("GetData 共用實作：0x%x" % get_data)
    for field in sys.argv[1:]:
        found = {}
        for p in loads(pe, offsets[field]):
            if any(get_data <= t < get_data + OVERLOADS for t in calls_after(pe, p)):
                found.setdefault(own.start(p), p)
        print("== %s（+0x%x）" % (field, offsets[field]))
        for start, p in sorted(found.items()):
            print("    0x%x %s（讀取處 0x%x）" % (start, names[start][0], p))


if __name__ == "__main__":
    main()
