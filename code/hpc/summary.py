import collections, glob, json, os, random, sys
d = sys.argv[1]; rnd = random.Random(7)
def load(n):
    p = os.path.join(d, n + '.jsonl'); g = collections.OrderedDict()
    if os.path.exists(p):
        for l in open(p):
            r = json.loads(l); g.setdefault(r['params']['name'], {})[r['params']['seed']] = r
    return g
def ci(x):
    if not x: return 'n/a'
    m = sum(x)/len(x); b = sorted(sum(rnd.choices(x, k=len(x)))/len(x) for _ in range(2000))
    return f'{m:.3g} [{b[49]:.3g}, {b[1949]:.3g}]'
V = ('S1', 'S2', 'S3neg', 'S3diff', 'stuck')
bad = lambda r: any(r[k] for k in V)
print('# QTrust pilot\n\nPilot run, not the measurement campaign of the paper. Limits of the model: see claims.yaml.\n')
print(open(os.path.join(d, 'env.txt')).read().join(['```\n', '```\n']))
c1 = []; c2 = {}
for e in ('gate16', 'gate64'):
    g = load(e)
    if not g: continue
    print(f'\n## {e}: runs with a violation\n\n| case | runs | violating | S1 | S2 | S3 balance | S3 mismatch | stuck |\n|---|--:|--:|--:|--:|--:|--:|--:|')
    for n in sorted(g):
        rs = list(g[n].values()); k = sum(map(bad, rs))
        print(f'| {n} | {len(rs)} | {k} | ' + ' | '.join(str(sum(1 for r in rs if r[v])) for v in V) + ' |')
        if n.endswith('/shield'): c1.append((e, n, k, len(rs)))
        else: c2[(e, n)] = (k, len(rs))
C = {}
for e in ('commit4', 'commit16', 'timeout4'):
    g = load(e)
    if not g: continue
    C[e] = g; ks = ('tps', 'lat_cross_p50', 'lat_cross_p95', 'lock_p50', 'lock_p95', 'xmsgs_per_tx')
    print(f'\n## {e}: mean over seeds [95% bootstrap interval]\n\n| case | runs | violating | abort rate | ' + ' | '.join(ks) + ' |\n|---|--:|--:|--:|' + '--:|'*len(ks))
    for n in sorted(g, key=lambda s: (s.split('/')[1:], s)):
        rs = list(g[n].values())
        ab = [r['cross_abort']/max(1, r['cross_abort']+r['cross_commit']) for r in rs]
        print(f'| {n} | {len(rs)} | {sum(map(bad, rs))} | {ci(ab)} | ' + ' | '.join(ci([r[k] for r in rs if r[k] >= 0]) for k in ks) + ' |')
print('\n## Model checking\n\n| model | views | variant as expected | complete | states | violation | s |\n|---|--:|---|---|--:|---|--:|')
mc = []
if os.path.exists(os.path.join(d, 'mcheck.jsonl')):
    for l in open(os.path.join(d, 'mcheck.jsonl')):
        r = json.loads(l); mc.append(r)
        print(f"| {r['model']} | {r['views']} | {r['as_expected']} | {r['complete']} | {r['states']} | {r['violation'] or '-'} | {r['sec']} |")
print('\n## Claims (claims.yaml, written before the run)\n')
f = [x for x in c1 if x[2]]
print('- C1', 'HOLDS in this run' if c1 and not f else f'REFUTED or no data: {f}', f'({sum(x[3] for x in c1)} shield runs)')
print('- C2', '; '.join(f'{e} {n}: {k}/{t}' for (e, n), (k, t) in c2.items()))
for e in ('commit4', 'commit16'):
    g = C.get(e)
    if not g: continue
    print(f'- C3 {e}:', '; '.join(f"{n} {sum(1 for r in g[n].values() if r['S3neg'])}/{len(g[n])}" for n in g if n.split('/')[1] in ('delay', 'stall')))
    for sc in ('benign', 'silent', 'hot', 'delay', 'stall'):
        a, b = g.get('mad/'+sc, {}), g.get('sbac/'+sc, {}); s = sorted(set(a) & set(b))
        ar = lambda r: r['cross_abort']/max(1, r['cross_abort']+r['cross_commit'])
        print(f"- C4/C5 {e} {sc}, mad minus sbac, paired by seed: lock_p95 {ci([a[i]['lock_p95']-b[i]['lock_p95'] for i in s])} s; p95 latency {ci([a[i]['lat_cross_p95']-b[i]['lat_cross_p95'] for i in s])} s; tps {ci([a[i]['tps']-b[i]['tps'] for i in s])}; abort rate {ci([ar(a[i])-ar(b[i]) for i in s])}")
fu = [r for r in mc if r['model'].startswith('full')]
print('- C6', '; '.join(f"{r['model']} views={r['views']}: {'ok' if r['complete'] and not r['violation'] else 'INCOMPLETE' if not r['violation'] else 'VIOLATION'}" for r in fu) or 'no data')
