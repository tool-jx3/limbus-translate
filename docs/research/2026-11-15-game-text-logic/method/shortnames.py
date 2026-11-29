#!/usr/bin/env python3
"""2 個字的既有名稱：在內文裡是不是當名稱用、現行譯文有沒有用既有譯名（14-short-names.md）。

  python3 -I shortnames.py <raw 資料夾> <tw 資料夾> <glossary/terms.yaml> <輸出.tsv>

批次只在名稱有 3 個字以上、含空格或加引號時提示既有譯名（existing.Index.Mentions），2 個字的
名稱容易和一般詞混淆，不提示。這支腳本列出名稱表（tw 的 .meta/names.json）裡 2 個字、全是韓文
的名稱，在名稱欄位以外的文字裡逐處找（前一個字不是韓文才算），看 EN 是否在句中以大寫寫出該名稱
的英文（去掉開頭的 The／A／An；句首、條列開頭不算），以此判斷那一處是不是當名稱用，並看譯文是否
用了既有譯名。JP、EN 依 dataList 的 id 對齊。分組：
  A  當名稱用的比例 ≥ 50% 且至少 2 處：建議加進詞彙表
  B  10%～50%：要逐個判斷（多是人名：對話裡常出現在句首或用別的稱呼）
  C  < 10%：多半是一般詞
  D  內文沒有出現
"""
import collections
import glob
import json
import os
import re
import sys

import yaml

raw, twroot, glossary_path, out_path = sys.argv[1:5]
tw = os.path.join(twroot, 'LimbusCompany_Data/Lang/zh-TW')
t = json.load(open(os.path.join(twroot, '.meta/names.json'), encoding='utf-8'))
fields=set(t['fields'])
# glossary KR
gl=yaml.safe_load(open(glossary_path,encoding='utf-8'))
gl=gl if isinstance(gl,list) else gl.get('terms',gl)
glkr={str(e.get('kr','')).strip() for e in gl if isinstance(e,dict)}
H=re.compile(r'[가-힣]')
def hangul(c): return bool(H.match(c))
cands=[]
for n in t['names']:
    kr=n['kr'].strip()
    if len(kr)!=2 or ' ' in kr or not all(hangul(c) for c in kr): continue
    vs=[v for v in n['variants']]
    src=collections.Counter()
    for v in vs:
        for e in v.get('examples',[]):
            f=e.split('|')[0]; b=re.sub(r'[-_].*','',f.replace('.json',''))
            src[b]+=1
    cands.append({'kr':kr,'variants':vs,'src':src,'in_glossary':kr in glkr})
print('2-char hangul names',len(cands),'in glossary',sum(c['in_glossary'] for c in cands),file=sys.stderr)
def walk(n,p=''):
    if isinstance(n,dict):
        for k,v in n.items(): yield from walk(v,p+'/'+k)
    elif isinstance(n,list):
        for i,v in enumerate(n): yield from walk(v,p+'/'+str(i))
    elif isinstance(n,str): yield p,n
def at(d,p):
    try:
        for x in p.split('/')[1:]: d=d[int(x)] if isinstance(d,list) else d[x]
        return d if isinstance(d,str) else ''
    except Exception: return ''
idx={c['kr']:c for c in cands}
first=collections.defaultdict(list)
for c in cands: first[c['kr'][0]].append(c)
for c in cands: c.update(hits=0,corr=0,used=0,miss=[],uncorr=[],enname=0,enused=0,enmiss=[])
for f in glob.glob(tw+'/**/*.json',recursive=True):
    name=os.path.relpath(f,tw); d,b=os.path.split(name)
    def L(l):
        try: return json.load(open(os.path.join(raw,l,d,l.upper()+'_'+b),encoding='utf-8-sig'))
        except Exception: return None
    kd=L('kr')
    if kd is None: continue
    try: zd=json.load(open(f,encoding='utf-8-sig'))
    except Exception: continue
    jd=L('jp'); ed=L('en')
    def idmap(doc):
        m={}
        if isinstance(doc,dict) and isinstance(doc.get('dataList'),list):
            for j,e in enumerate(doc['dataList']):
                if isinstance(e,dict) and 'id' in e: m.setdefault(str(e['id']),j)
        return m
    kl=kd.get('dataList') if isinstance(kd,dict) else None
    jm,em=idmap(jd),idmap(ed)
    def other(doc,m,p):
        mm=re.match(r'/dataList/(\d+)(/.*)?$',p)
        if mm and isinstance(kl,list):
            e=kl[int(mm.group(1))]
            if isinstance(e,dict) and 'id' in e and str(e['id']) in m:
                return at(doc,'/dataList/%d%s'%(m[str(e['id'])],mm.group(2) or ''))
        return at(doc,p)
    for p,kr in walk(kd):
        fld=p.split('/')[-1]
        if fld in fields or len(kr)<3: continue
        plain=re.sub(r'<[^>]+>','',kr)
        seen=set()
        for i,ch in enumerate(plain):
            for c in first.get(ch,()):
                k=c['kr']
                if k in seen or plain[i:i+2]!=k: continue
                if i>0 and hangul(plain[i-1]): continue   # inside a longer word
                seen.add(k)
                jp=other(jd,jm,p) if jd else ''; en=other(ed,em,p) if ed else ''; zh=at(zd,p)
                c['hits']+=1
                ok=False
                for v in c['variants']:
                    if (v.get('jp') and v['jp'] in jp) or (v.get('en') and re.search(r'(?<![A-Za-z])'+re.escape(v['en'])+r'(?![a-z])',en)): ok=True
                rs=[r['zh'] for v in c['variants'] for r in v['renderings']]
                en_hit=False
                for v in c['variants']:
                    ve=re.sub(r'^(The|A|An) ','',v.get('en') or '')
                    if ve[:1].isupper():
                        for m in re.finditer(r'(?<![A-Za-z])'+re.escape(ve)+r'(?![a-z])',en):
                            pre=en[:m.start()].rstrip(' "\'(<[')
                            if pre and not re.search(r'[.!?:\n>\]]$|^\s*$',pre) and not re.search(r'(^|\n)\s*[-·•]?\s*$',en[:m.start()]):
                                en_hit=True
                if en_hit:
                    c['enname']+=1
                    if any(r in zh for r in [r['zh'] for v in c['variants'] for r in v['renderings']]): c['enused']+=1
                    elif len(c['enmiss'])<3: c['enmiss'].append((name+p,plain[max(0,i-12):i+14].replace('\n','⏎'),en[:70].replace('\n','⏎'),zh[:50].replace('\n','⏎')))
                if ok:
                    c['corr']+=1
                    if any(r in zh for r in rs): c['used']+=1
                    elif len(c['miss'])<4: c['miss'].append((name+p,plain[max(0,i-12):i+14].replace('\n','⏎'),zh[:50].replace('\n','⏎')))
                elif len(c['uncorr'])<2: c['uncorr'].append((name+p,plain[max(0,i-12):i+14].replace('\n','⏎')))
out=[]
for c in cands:
    v0=c['variants'][0]
    out.append({'kr':c['kr'],'jp':v0.get('jp',''),'en':v0.get('en',''),'zh':v0['renderings'][0]['zh'],
      'renderings':[(r['zh'],r['units']) for v in c['variants'] for r in v['renderings']],
      'src':dict(c['src'].most_common(3)),'in_glossary':c['in_glossary'],'hits':c['hits'],'corr':c['corr'],'used':c['used'],'miss':c['miss'],'uncorr':c['uncorr'],'enname':c['enname'],'enused':c['enused'],'enmiss':c['enmiss']})
for x in out:
    h = x['hits']
    r = x['enname'] / h if h else 0
    x['group'] = 'D' if h == 0 else 'A' if x['enname'] >= 2 and r >= 0.5 else 'C' if r < 0.1 else 'B'
with open(out_path, 'w', encoding='utf-8') as f:
    f.write('group\tkr\tjp\ten\tzh\tother_zh\tsource\tin_glossary\thits\tname_uses\tname_uses_with_zh\n')
    for x in sorted(out, key=lambda x: (x['group'], x['kr'])):
        f.write('\t'.join(str(v) for v in [x['group'], x['kr'], x['jp'], x['en'], x['zh'],
                '；'.join(z for z, _ in x['renderings'][1:]), ','.join(list(x['src'])[:2]),
                str(x['in_glossary']).lower(), x['hits'], x['enname'], x['enused']]) + '\n')
print(collections.Counter(x['group'] for x in out if not x['in_glossary']), file=sys.stderr)
