import re,sys,subprocess
moved=set()
for f in ['connection','delivery','events']:
    s=open(f'internal/model/players/{f}.go').read()
    for m in re.finditer(r'^(?:type|func|var|const) (?:\([^)]*\) )?(\w+)',s,re.M): moved.add(m.group(1))
    for m in re.finditer(r'^\t(\w+)\s+\w*\s*=',s,re.M): moved.add(m.group(1))
    for blk in re.finditer(r'^const \((.*?)^\)',s,re.M|re.S):
        for m in re.finditer(r'^\t(\w+)',blk.group(1),re.M): moved.add(m.group(1))
moved={m for m in moved if m[0].isupper()}
print(sorted(moved),file=sys.stderr)
for p in sys.argv[1:]:
    s=open(p).read()
    m=re.search(r'^\t(?:(\w+) )?"finga/internal/model/account"\n',s,re.M)
    if not m: continue
    alias=m.group(1) or 'account'
    body=s[m.end():]
    mv=set();st=set()
    for mm in re.finditer(r'\b'+alias+r'\.(\w+)',body):
        (mv if mm.group(1) in moved else st).add(mm.group(1))
    print(p,'moved',len(mv),'stay',sorted(st))

if '--apply' in sys.argv: pass
