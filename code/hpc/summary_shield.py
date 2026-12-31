import collections, json, math, os, random, sys
d = sys.argv[1]; rnd = random.Random(7)
def load(n):
    p = os.path.join(d, n + '.jsonl'); g = collections.OrderedDict()
    if os.path.exists(p):
        for l in open(p):
            r = json.loads(l); g.setdefault(r['params']['name'], {})[r['params']['seed']] = r
    return g
def mean(x): return sum(x)/len(x)
def boot(x):
    b = sorted(mean(rnd.choices(x, k=len(x))) for _ in range(1000)); return b[24], b[974]
def ci(x):
    if not x: return 'n/a'
    lo, hi = boot(x); return f'{mean(x):.3g} [{lo:.3g}, {hi:.3g}]'
V = ('S1', 'S2', 'S3neg', 'S3diff', 'stuck')
bad = lambda r: any(r[k] for k in V)
def ab(r):
    a = r['cross_abort'] + r['expired']; return a / max(1, a + r['cross_commit'])
def on(r):
    q = r['params']['rules']; return all(q[k] for k in ('R1','R2','R3','R4','R5','CertLock','LateGuard','Carry')) and not (q['R5Pre'] or q['R5NoFreeze'] or q['R5NoRef'])
def pair(g, a, b, f): s = sorted(set(g.get(a, {})) & set(g.get(b, {}))); return [f(g[a][i]) - f(g[b][i]) for i in s]
E = {e: load(e) for e in ('gate16', 'gate64', 'live', 'over4', 'over16', 'comp4', 'r2', 'r4', 'r5')}
print('# QTrust shield campaign\n\nSimulation. Limits and claims: claims_shield.yaml, written before the run.\n\n```\n' + open(os.path.join(d, 'env.txt')).read() + '```')
for e in ('gate16', 'gate64'):
    if not E[e]: continue
    print(f'\n## {e}: runs with a violation\n\n| case | runs | violating | S1 | S2 | S3 balance | S3 mismatch | stuck | runs with a bad draw |\n|---|--:|--:|--:|--:|--:|--:|--:|--:|')
    for n in sorted(E[e]):
        rs = list(E[e][n].values())
        print(f'| {n} | {len(rs)} | {sum(map(bad, rs))} | ' + ' | '.join(str(sum(1 for r in rs if r[v])) for v in V) + f" | {sum(1 for r in rs if r['bad_draws'])} |")
cols = {'over4': 'tps lat_local_p50 lat_local_p95 lat_cross_p50 lat_cross_p95 gap_mean', 'live': 'undecided mig_open tps draws switches mig_ok',
  'comp4': 'tps lat_local_p50 lat_local_p95 lat_cross_p95 draws switches mig_ok outage_mean', 'r2': 'switches sw_done sw_delay_mean sw_delay_p95 tps lat_local_p50 lat_local_p95 lat_cross_p95 gap_p99 outage_mean',
  'r4': 'draws boundary_mean outage_mean outage_max tps lat_local_p95 lat_cross_p95', 'r5': 'tps lat_local_p50 lat_cross_p95 mig_ok mig_refused mig_abort unavail_mean unavail_p95 ab_frozen'}
cols['over16'] = cols['over4']
for e in ('live', 'over4', 'over16', 'r2', 'r4', 'r5', 'comp4'):
    if not E[e]: continue
    ks = cols[e].split()
    print(f'\n## {e}: mean over seeds [95% bootstrap interval]\n\n| case | runs | violating | abort rate | ' + ' | '.join(ks) + ' |\n|---|--:|--:|--:|' + '--:|'*len(ks))
    for n in sorted(E[e]):
        rs = list(E[e][n].values())
        print(f'| {n} | {len(rs)} | {sum(map(bad, rs))} | {ci([ab(r) for r in rs])} | ' + ' | '.join(ci([r[k] for r in rs if r[k] >= 0]) for k in ks) + ' |')
print('\n## Claims\n')
ok = lambda c: 'HOLDS' if c else 'FAILS'
al = [(e, n, r) for e in E for n in E[e] for r in E[e][n].values()]
sh = [x for x in al if on(x[2])]; good = [x for x in sh if not x[2]['bad_draws']]
f = [(e, n, r['params']['seed']) for e, n, r in good if bad(r) or r['miss'] or r['open_at_draw']]
print(f'- P1 {ok(good and not f)}: {len(f)} violating of {len(good)} shield runs with good draws {f[:5]}; {len(sh)-len(good)} shield runs had a bad draw, {sum(1 for x in sh if x[2]["bad_draws"] and bad(x[2]))} of them violated.')
for e in ('gate16', 'gate64'):
    z = {n: (sum(map(bad, g.values())), len(g)) for n, g in E[e].items() if n.split('/')[1] in ('removed', 'none')}
    if z: print(f'- P2 {e} {ok(all(k for n, (k, _) in z.items() if n != "R4/removed"))}: ' + '; '.join(f'{n} {k}/{t}' for n, (k, t) in sorted(z.items())))
def union(K, n, b):
    m = (n-1)//3 + 1; one = sum(math.comb(b, x)*math.comb(K-b, n-x) for x in range(m, n+1))/math.comb(K, n); return one
for e, n in (('gate16', 16), ('gate64', 64)):
    rs = [r for c in ('R4/removed', 'R4/shield') for r in E[e].get(c, {}).values()]
    if not rs: continue
    b, t = sum(r['bad_draws'] for r in rs), sum(r['draws'] for r in rs); one = union(4*n, n, int(rs[0]['params']['F']*4*n))
    p = b/t; z = 1.96; c = (p + z*z/2/t)/(1+z*z/t); h = z*math.sqrt(p*(1-p)/t + z*z/4/t/t)/(1+z*z/t)
    print(f'- P3 {e} {ok(c-h <= 4*one and c+h >= 4*one*(1-1.5*one) and not any(bad(r) and not r["bad_draws"] for r in rs))}: {b}/{t} bad draws = {p:.4f} [{c-h:.4f}, {c+h:.4f}], union bound {4*one:.4f}; draws per run removed {mean([r["draws"] for r in E[e]["R4/removed"].values()]):.1f}, shield {mean([r["draws"] for r in E[e]["R4/shield"].values()]):.1f}')
for e in ('over4', 'over16'):
    for n in sorted(E[e]):
        if '/on/' not in n: continue
        o = n.replace('/on/', '/off/'); res = []
        for k, lim in (('tps', .02), ('lat_local_p50', .05)):
            x = pair(E[e], n, o, lambda r: r[k])
            if not x: continue
            m = mean([r[k] for r in E[e][o].values()]); lo, hi = boot(x); res.append((lo > -lim*m and hi < lim*m, f'{k} {100*mean(x)/m:+.2f}% [{100*lo/m:+.2f}, {100*hi/m:+.2f}]'))
        if res: print(f'- P4 {e} {n} {ok(all(a for a, _ in res))}: ' + '; '.join(b for _, b in res))
g = E['r2']
for n in sorted(g):
    if 'flat-now' in n: print(f"- P5 {n}{' ' + ok(any(r['S1'] for r in g[n].values())) if n.endswith('F0') else ''}: S1 in {sum(1 for r in g[n].values() if r['S1'])}/{len(g[n])}")
for n in sorted(g):
    if 'ep-stop' in n:
        x = pair(g, n, n.replace('ep-stop', 'ep-epoch'), lambda r: r['sw_delay_mean'])
        if x: lo, hi = boot(x); print(f'- P6 {n} {ok(hi < 0)}: delay stop - epoch {ci(x)} s')
    if 'flat-stop' in n:
        x = [r['sw_delay_mean'] for r in g[n].values() if r['sw_delay_mean'] >= 0]
        if x: print(f"- P6 {n}{' ' + ok(mean(x) < 2) if n.endswith('F0') else ''}: delay {ci(x)} s; tps minus no switch {ci(pair(g, n, n.replace('flat-stop', 'flat-none'), lambda r: r['tps']))}")
g = E['r5']
for n in sorted(g):
    if '/freeze/' in n and n.replace('freeze', 'instant') in g:
        i = n.replace('freeze', 'instant'); x = pair(g, n, i, lambda r: r['tps']); m = mean([r['tps'] for r in g[i].values()]); lo, hi = boot(x)
        print(f'- P7 {n} {ok(lo > -.05*m)}: tps freeze - instant {100*mean(x)/m:+.2f}% [{100*lo/m:+.2f}, {100*hi/m:+.2f}]; abort rate {ci(pair(g, n, i, ab))}; instant violated in {sum(map(bad, g[i].values()))}/{len(g[i])}')
g = E['r4']
for n in sorted(g):
    if '/draws1/' in n or '/draws3/' in n:
        z = n.replace('draws1', 'draws0').replace('draws3', 'draws0')
        print(f"- P8 {n}: boundary {ci([r['boundary_mean'] for r in g[n].values() if r['boundary_mean'] >= 0])} s, outage {ci([r['outage_mean'] for r in g[n].values() if r['outage_mean'] >= 0])} s, tps {ci(pair(g, n, z, lambda r: r['tps']))}, p95 local {ci(pair(g, n, z, lambda r: r['lat_local_p95']))} s, abort rate {ci(pair(g, n, z, ab))}")
g = E['comp4']
for n in sorted(g):
    if not n.startswith('idle'):
        z = 'idle/' + n.split('/')[1]
        print(f"- P9 {n} minus idle: tps {ci(pair(g, n, z, lambda r: r['tps']))}, p95 local {ci(pair(g, n, z, lambda r: r['lat_local_p95']))} s, p95 cross {ci(pair(g, n, z, lambda r: r['lat_cross_p95']))} s, abort rate {ci(pair(g, n, z, ab))}")
if E['live']:
    rs = [r for q in E['live'].values() for r in q.values()]
    print(f"- P10 {ok(not any(r['undecided'] or r['mig_open'] for r in rs))}: {sum(1 for r in rs if r['undecided'] or r['mig_open'])} of {len(rs)} runs with an open transaction")
