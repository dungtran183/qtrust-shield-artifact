#!/usr/bin/env python3
import sys
sys.path.pop(0)
import collections, json, os, random, statistics as st

D = sys.argv[1] if len(sys.argv) > 1 else 'results/policy/'
LIMIT = 3.0
WIDE = 5.9
runs = collections.defaultdict(dict)
for f in ['plmain', 'plhigh', 'plsustain', 'plscale']:
    p = os.path.join(D, f + '.jsonl')
    if not os.path.exists(p):
        print('missing', f)
        continue
    for l in open(p):
        r = json.loads(l)
        assert r['params']['seed'] not in runs[f + ':' + r['params']['name']]
        runs[f + ':' + r['params']['name']][r['params']['seed']] = r

cross = lambda r: 100 * r['offered_cross'] / r['offered']
in30 = lambda r: 100 * (r['local_in30'] + r['cross_in30']) / r['offered']
lat = lambda r: r['lat_mean']
viol = lambda r: r['S1'] + r['S2'] + r['S3neg'] + r['S3diff'] + (not r['conserve'])
left = lambda r: r['undecided'] + r['stuck'] + r['mig_open'] + r['open_dst'] + r['one_sided'] + r['pend_cross'] + r['pend_local']


def interval(rows, stat, level=95, n=20000):
    q = random.Random(7)
    m = sorted(stat(q.choices(rows, k=len(rows))) for _ in range(n))
    a = (1 - level / 100) / 2
    return stat(rows), m[int(a * n)], m[int((1 - a) * n) - 1]


def paired(a, b, f):
    A, B = runs[a], runs[b]
    assert sorted(A) == sorted(B) and all(A[s]['offered'] == B[s]['offered'] for s in A), (a, b)
    return [(f(A[s]), f(B[s])) for s in sorted(A)]


def diff(a, b, f, level=95):
    return interval(paired(a, b, f), lambda r: st.fmean(x - y for x, y in r), level)


def kept(k, pol='learned', mode='drain'):
    I, S, X = (runs[k + m] for m in ('/idle', f'/{pol}/{mode}', f'/{pol}/ideal'))
    rows = [(cross(I[s]), cross(S[s]), cross(X[s])) for s in sorted(I)]
    return interval(rows, lambda r: sum(x[0] - x[1] for x in r) / (sum(x[0] - x[2] for x in r) or float('nan')))


def sustained(arm, limit=LIMIT):
    out = collections.defaultdict(float)
    stop = set()
    for r in sorted({v['params']['rate'] for k in runs if k.startswith('plsustain:') for v in runs[k].values()}):
        for s, v in runs[f'plsustain:r{r:g}/{arm}'].items():
            out[s] += 0
            if s not in stop and v['lat_p95'] < limit:
                out[s] = r
            else:
                stop.add(s)
    return out


def main():
    print('%-34s %3s %7s %8s %8s %7s %7s %6s %6s %6s' % ('configuration', 'n', 'cross %', 'mean (s)', 'p95 (s)', 'in 30 s', 'hot %', 'asked', 'done', 'util'))
    for k in sorted(runs):
        v = list(runs[k].values())
        a = lambda f: st.fmean(map(f, v))
        print('%-34s %3d %7.1f %8.2f %8.2f %7.2f %7.1f %6.0f %6.0f %6.2f' % (k, len(v), a(cross), a(lat), a(lambda r: r['lat_p95']), a(in30),
              a(lambda r: 100 * r['hot_cross'] / r['hot_offered']), a(lambda r: r['mig_asked']), a(lambda r: r['mig_ok']), a(lambda r: r['cpu_util'])))
    full = [r for k in runs if '/ideal' not in k for r in runs[k].values()]
    good = [r for r in full if r['bad_draws'] == 0]
    a1 = sum(1 for r in good if viol(r)), sum(1 for r in good if left(r))
    print('\nA1 runs %d, good draws %d, with violation %d, with open work %d -> %s; after bad draws: %d violating of %d' % (
        len(full), len(good), *a1, 'met' if a1 == (0, 0) else 'MISSED', sum(1 for r in full if r['bad_draws'] and viol(r)), len(full) - len(good)))

    def show(name, x, ok, unit=''):
        print('%-46s %+8.3f [%+.3f, %+.3f] %s%s' % (name, *x, unit, '' if ok is None else ' -> met' if ok else ' -> MISSED'))

    for e, F in [(e, F) for e in ('plmain', 'plhigh') for F in ('F0', 'F0.1')]:
        k = f'{e}:k4/{F}'
        if k + '/idle' not in runs:
            continue
        if F == 'F0':
            print('\nmain load' if e == 'plmain' else '\nhigh load, the same comparisons without margin')
        x = diff(k + '/learned/ideal', k + '/idle', cross); show(f'A2 {F} cross, learned/ideal - idle', x, x[2] < 0)
        x = diff(k + '/learned/ideal', k + '/idle', lat); show(f'A2 {F} latency, learned/ideal - idle', x, x[2] < 0)
        x = diff(k + '/learned/drain', k + '/idle', lat, 97.5); show(f'A3 {F} latency, learned/drain - idle (97.5%)', x, x[2] < 0)
        x = diff(k + '/learned/drain', k + '/idle', in30, 97.5); show(f'A3 {F} in 30 s, learned/drain - idle (97.5%)', x, x[1] > -1)
        x = kept(k); show(f'A4 {F} kept, learned/drain', x, x[1] >= (0.8 if F == 'F0' else 0.6))
        x = diff(k + '/clpa/drain', k + '/idle', cross); show(f'A5 {F} cross, clpa/drain - idle', x, x[2] < 0)
        x = diff(k + '/learned/resubmit', k + '/idle/resubmit', lat, 97.5); show(f'A7 {F} latency, both resubmit (97.5%)', x, x[2] < 0)
        x = diff(k + '/learned/resubmit', k + '/idle/resubmit', in30, 97.5); show(f'A7 {F} in 30 s, both resubmit (97.5%)', x, x[1] > -1)
        show(f'   {F} kept, learned/refuse', kept(k, mode='refuse'), None)
        show(f'   {F} kept, clpa/drain', kept(k, 'clpa'), None)
        for a, b in [('clpa/drain', 'learned/drain'), ('learned/refuse', 'learned/drain'), ('poisoned/drain', 'idle')]:
            show(f'   {F} cross, {a} - {b}', diff(f'{k}/{a}', f'{k}/{b}', cross), None)
            show(f'   {F} latency, {a} - {b}', diff(f'{k}/{a}', f'{k}/{b}', lat), None)
        for i in range(3):
            I, S = runs[k + '/idle'], runs[k + '/learned/drain']
            q = [s for s in sorted(I) if (s - 1101) % 3 == i]
            print('   %s training %d: cross %.1f against %.1f, latency %.2f against %.2f' % (F, i + 1, *(st.fmean(f(r[s]) for s in q) for f in (cross, lat) for r in (S, I))))
    if any(k.startswith('plsustain:') for k in runs):
        I, S = sustained('idle'), sustained('learned/drain')
        x = interval([(S[s], I[s]) for s in sorted(I)], lambda r: st.fmean(a - b for a, b in r))
        show('A6 sustained load, learned/drain - idle', x, x[1] > 0, 'tx/s per shard')
        I, S = sustained('idle', WIDE), sustained('learned/drain', WIDE)
        show('   the same with the wide limit', interval([(S[s], I[s]) for s in sorted(I)], lambda r: st.fmean(a - b for a, b in r)), None, 'tx/s per shard')
        print('   means: idle %.1f, learned/drain %.1f, learned/ideal %.1f' % tuple(st.fmean(sustained(a).values()) for a in ('idle', 'learned/drain', 'learned/ideal')))
    if 'plscale:k16/F0/idle' in runs:
        k = 'plscale:k16/F0'
        show('   k = 16 kept, learned/drain', kept(k), None)
        for f, n in ((cross, 'cross'), (lat, 'latency')):
            show(f'   k = 16 {n}, learned/drain - idle', diff(k + '/learned/drain', k + '/idle', f), None)


if __name__ == '__main__':
    main()
