import re,sys
PL={'Commands','NewCommands','CommandsDeps','CommandsItems','CommandsObserver','CommandsOptions','CommandsSessions','CommandsSocial','CommandsWorld','Connection','Connections','NewConnections','ConnectionsDeps','ConnectionsItems','ConnectionsObserver','ConnectionsOptions','ConnectionsPvp','ConnectionsSocial','ConnectionsWorld','Join','Outbox','Streams','NewStreams','StreamsAccount','StreamsDeps','StreamsOptions','StreamsPvp','StreamsSessions','StreamsSocial','StreamsWorld'}
for p in sys.argv[1:]:
    s=open(p).read()
    m=re.search(r'^\t(?:(\w+) )?"finga/internal/application/account"\n',s,re.M)
    if not m: continue
    alias=m.group(1) or 'account'
    used_pl=set(); used_ac=set()
    def rep(mm):
        n=mm.group(1)
        if n in PL: used_pl.add(n); return 'players.'+n
        used_ac.add(n); return mm.group(0)
    body=s[m.end():]
    body=re.sub(r'\b'+alias+r'\.(\w+)',rep,body)
    s=s[:m.end()]+body
    if not used_ac:
        s=s[:m.start()]+s[m.end():]
    if used_pl and '"finga/internal/players"' not in s:
        s=s.replace('\t"finga/internal/model/','\t"finga/internal/players"\n\t"finga/internal/model/',1) if False else re.sub(r'(import \([^)]*?)\n\)\n',lambda mm:mm.group(1)+'\n\n\t"finga/internal/players"\n)\n',s,count=1,flags=re.S)
    open(p,'w').write(s)
    print(p,sorted(used_pl),sorted(used_ac)[:6])
