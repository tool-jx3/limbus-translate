#!/usr/bin/env python3
"""KR 技能文字裡沒寫名稱的數字，是第一個數字還是回數（12-buff-quantities.md 第 6 節第 4 項）。

  python3 -I barenumbers.py <靜態資料 JSON 資料夾> <raw 資料夾> <data/buff-quantities.tsv> <輸出.json>

找出 KR_Skills*.json 裡「[X] N 부여／얻음／증가」（[X] 後面沒有 위력／횟수）的數字，和同一個技能
（以 id 對到靜態資料裡有 skillData 的物件）給 X 的 buffData 比對：N 等於 stack（或 value、或腳本名
結尾的數字）算「第一個數量」，等於 turn 算「回數」。以整個技能為單位比對，還沒對到個別硬幣，
所以「兩者皆可」多半是同一技能裡別的效果剛好用了同一個數字。印出各類次數，例子寫進輸出 JSON。
"""
import collections
import glob
import json
import os
import re
import sys

static,raw,tsv=sys.argv[1:4]
cls={}
for line in open(tsv,encoding='utf-8').read().splitlines()[1:]:
    c=line.split('\t'); cls[c[0]]=c[4]
def load(f):
    try: return json.load(open(f,encoding='utf-8-sig'))
    except Exception: return None
G=collections.defaultdict(list)
def scripts(n,acc):
    if isinstance(n,dict):
        b=n.get('buffData')
        if 'scriptName' in n and isinstance(b,dict) and b.get('buffKeyword'):
            acc.append((b['buffKeyword'],str(b.get('stack')),str(b.get('turn')),str(b.get('value')),n['scriptName']))
        for v in n.values(): scripts(v,acc)
    elif isinstance(n,list):
        for v in n: scripts(v,acc)
def ent(n):
    if isinstance(n,dict):
        if 'skillData' in n and 'id' in n:
            a=[]; scripts(n,a); G[n['id']]+=a
        for v in n.values(): ent(v)
    elif isinstance(n,list):
        for v in n: ent(v)
for fn in glob.glob(static+'/*.json'):
    if 'skill' in os.path.basename(fn): ent(load(fn))
def strings(n):
    if isinstance(n,dict):
        for v in n.values(): yield from strings(v)
    elif isinstance(n,list):
        for v in n: yield from strings(v)
    elif isinstance(n,str): yield n
rx=re.compile(r'\[(\w+)\]\s*(?:<[^>]+>)?(\d+)(?:</[^>]+>)?\s*(?:부여|얻음|증가|을 얻|를 얻|을 부여|를 부여)')
res=collections.Counter(); ex=collections.defaultdict(list)
for f in glob.glob(raw+'/kr/KR_Skills*.json'):
    d=load(f)
    if not isinstance(d,dict): continue
    for e in d.get('dataList',[]):
        sc=G.get(e.get('id'),[])
        for s in strings(e):
            for m in rx.finditer(s):
                b,n=m.group(1),m.group(2)
                c=cls.get(b)
                if c is None: continue
                ps=[p for p in sc if p[0]==b]
                if not ps: v='無buffData'
                else:
                    st=any(n in (p[1],p[3]) or p[4].endswith('_'+n) or re.search(r'_'+b+r'_'+n+r'_0$',p[4]) for p in ps)
                    tu=any(n==p[2] or re.search(r'_'+b+r'_0_'+n+r'$',p[4]) for p in ps)
                    v='第一個數量' if st and not tu else '回數' if tu and not st else '兩者皆可' if st and tu else '都不符'
                res[(c,v)]+=1
                if len(ex[(c,v)])<400: ex[(c,v)].append((b,n,os.path.basename(f),e.get('id'),s[max(0,m.start()-15):m.end()+12].replace('\n','⏎'),[p[1:4] for p in ps][:3]))
for k,v in sorted(res.items()): print(v,k)
json.dump({f'{k[0]}|{k[1]}':v for k,v in ex.items()},open(sys.argv[4],'w'),ensure_ascii=False,indent=0)
