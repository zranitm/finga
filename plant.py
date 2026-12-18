import subprocess,sys
plants=[
 ("internal/dependencies/process.go","for _, closer := range slices.Backward(p.closers) {\n\t\tcloser()","var _ = slices.Max[[]int]\n\tfor _, closer := range p.closers {\n\t\tcloser()","./internal/dependencies","TestAProcessRunsItsTasks"),
 ("internal/dependencies/healthcheck.go","(host != \"\" && !net.ParseIP(host).IsUnspecified())","(!net.ParseIP(host).IsUnspecified())","./internal/dependencies","TestHealthcheck"),
]
for f,old,new,pkg,run in plants:
    s=open(f).read()
    if old not in s: print("MISSING",f,old[:40]); continue
    open(f,'w').write(s.replace(old,new,1))
    r=subprocess.run(["go","test","-count=1","-timeout","90s","-run",run,pkg],capture_output=True,text=True)
    subprocess.run(["git","checkout","--",f])
    print("CAUGHT" if r.returncode!=0 else "SURVIVED",f,old[:50].replace("\n"," "),"|",(r.stdout+r.stderr).strip().splitlines()[-1][:90] if (r.stdout+r.stderr).strip() else "")
