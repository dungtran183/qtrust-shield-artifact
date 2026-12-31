import json,sys,collections
A={}
for l in open(sys.argv[2]):
    d=json.loads(l); A[d['params']['name'],d['params']['seed']]=d
c=collections.Counter(); n=collections.Counter()
for l in open(sys.argv[1]):
    d=json.loads(l); a=A[d['params']['name'],d['params']['seed']]; m=d['params']['name']; n[m]+=1
    f=[q for q in d if q not in('wall_s',) and d[q]!=a.get(q)]
    if f: c[m]+=1; print('  differs',m,d['params']['seed'],len(f),'fields; latency',round(a['lat_mean'],3),round(d['lat_mean'],3))
for m in sorted(n): print(m,'runs',n[m],'different',c[m])
