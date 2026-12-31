#!/usr/bin/env python3
import sys
sys.path.pop(0)
import importlib.util, json, os, statistics as st

here = os.path.dirname(os.path.abspath(__file__))
only_open = sys.argv[2] if len(sys.argv) > 2 and sys.argv[1] == '--open' else None
D = sys.argv[1] if len(sys.argv) > 1 and not only_open else 'results/policy_fix/'
sys.argv = [sys.argv[0], '/nonexistent' if only_open else D]
if only_open:
    sys.stdout, out = open(os.devnull, 'w'), sys.stdout
sys.path.insert(0, here)
spec = importlib.util.spec_from_file_location('policy', os.path.join(here, 'policy.py'))
P = importlib.util.module_from_spec(spec)
spec.loader.exec_module(P)
runs, cross, in30, lat, diff = P.runs, P.cross, P.in30, P.lat, P.diff
load = lambda f: [json.loads(l) for l in open(f)] if os.path.exists(f) else []

if only_open:
    sys.stdout = out
    for r in load(only_open):
        if not r['params'].get('ideal') and P.left(r):
            print(r['params']['name'], r['params']['seed'])
    sys.exit()


def show(name, x, ok, unit=''):
    print('%-58s %+8.3f [%+.3f, %+.3f] %s%s' % (name, *x, unit, '' if ok is None else ' -> met' if ok else ' -> MISSED'))


def c1():
    full, again = [], {}
    for f in ('plmain', 'plhigh', 'plsustain', 'plscale'):
        for r in load(os.path.join(D, f + '_7200.jsonl')):
            again[f, r['params']['name'], r['params']['seed']] = r
    late = 0
    for f in ('plmain', 'plhigh', 'plsustain', 'plscale'):
        for k in runs:
            if not k.startswith(f + ':') or '/ideal' in k:
                continue
            for s, r in runs[k].items():
                if P.left(r):
                    late += 1
                    x = again.get((f, k.split(':', 1)[1], s))
                    if x is None:
                        print('   no repetition of', k, s)
                    else:
                        print('   repetition is another run:', k, s) if any(x[q] != r[q] for q in ('offered', 'offered_cross', 'local_in30', 'cross_in30')) else None
                        r = x
                full.append(r)
    gate = load(os.path.join(D, 'lockgate.jsonl'))
    good = [r for r in full + gate if r['bad_draws'] == 0]
    v, o, m = (sum(1 for r in good if f(r)) for f in (P.viol, P.left, lambda r: r['miss']))
    print('C1 runs %d (attacks %d), good draws %d, violation %d, R5 not met at execution %d, open after 900 s %d, open after 7200 s %d -> %s' % (
        len(full + gate), len(gate), len(good), v, m, late, o, 'met' if v == o == m == 0 else 'MISSED'))


def main():
    print('%-40s %3s %7s %8s %8s %7s %6s %6s %6s %6s' % ('configuration', 'n', 'cross %', 'mean (s)', 'p95 (s)', 'in 30 s', 'asked', 'done', 'unav.', 'util'))
    for k in sorted(runs):
        v = list(runs[k].values())
        a = lambda f: st.fmean(map(f, v))
        print('%-40s %3d %7.1f %8.2f %8.2f %7.2f %6.0f %6.0f %6.2f %6.2f' % (k, len(v), a(cross), a(lat), a(lambda r: r['lat_p95']), a(in30),
              a(lambda r: r['mig_asked']), a(lambda r: r['mig_ok']), a(lambda r: r['unavail_mean']), a(lambda r: r['cpu_util'])))
    print()
    c1()
    for e, F in [(e, F) for e in ('plmain', 'plhigh') for F in ('F0', 'F0.1')]:
        k = f'{e}:k4/{F}'
        if k + '/idle' not in runs:
            continue
        if F == 'F0':
            print('\nmain load' if e == 'plmain' else '\nhigh load, the same comparisons without margin')
        L, I = k + '/learned', k + '/idle'
        x = diff(L + '/ideal', I, cross); show(f'C2 {F} cross, learned/ideal - idle', x, x[2] < 0)
        x = diff(L + '/ideal', I, lat); show(f'C2 {F} latency, learned/ideal - idle', x, x[2] < 0)
        x = diff(L + '/drain', I, lat, 97.5); show(f'C3 {F} latency, learned/drain - idle (97.5%)', x, x[2] < 0)
        x = diff(L + '/drain', I, in30, 97.5); show(f'C3 {F} in 30 s, learned/drain - idle (97.5%)', x, x[1] > -1)
        x = P.kept(k); show(f'C4 {F} kept, learned/drain', x, x[1] >= (0.8 if F == 'F0' else 0.6))
        x = diff(k + '/clpa/drain', I, cross); show(f'C5 {F} cross, clpa/drain - idle', x, x[2] < 0)
        x = diff(L + '/resubmit', I + '/resubmit', lat, 97.5); show(f'C7 {F} latency, both resubmit (97.5%)', x, x[2] < 0)
        x = diff(L + '/resubmit', I + '/resubmit', in30, 97.5); show(f'C7 {F} in 30 s, both resubmit (97.5%)', x, x[1] > -1)
        if e == 'plmain':
            m = F == 'F0'
            x = diff(L + '/resubmit', L + '/resubmit-strict', lat); show(f'C8 {F} latency, resubmit, new - old check', x, x[2] < 0 if m else None)
            x = diff(L + '/resubmit', L + '/resubmit-strict', in30); show(f'C8 {F} in 30 s, resubmit, new - old check', x, x[1] > 0 if m else None)
            for f, n in ((lat, 'latency'), (in30, 'in 30 s')):
                show(f'   {F} {n}, drain, new - old check', diff(L + '/drain', L + '/drain-strict', f), None)
            for f, n in ((lat, 'latency'), (in30, 'in 30 s')):
                show(f'   {F} {n}, old check, drain - idle (97.5%)', diff(L + '/drain-strict', I, f, 97.5), None)
                show(f'   {F} {n}, old check, both resubmit (97.5%)', diff(L + '/resubmit-strict', I + '/resubmit', f, 97.5), None)
        show(f'   {F} kept, learned/refuse', P.kept(k, mode='refuse'), None)
        show(f'   {F} kept, clpa/drain', P.kept(k, 'clpa'), None)
        for a, b in [('clpa/drain', 'learned/drain'), ('learned/refuse', 'learned/drain'), ('poisoned/drain', 'idle')]:
            for f, n in ((cross, 'cross'), (lat, 'latency'), (in30, 'in 30 s')):
                show(f'   {F} {n}, {a} - {b}', diff(f'{k}/{a}', f'{k}/{b}', f), None)
        for i in range(3):
            A, B = runs[I], runs[L + '/drain']
            q = [s for s in sorted(A) if (s - 1201) % 3 == i]
            print('   %s training %d: cross %.1f against %.1f, latency %.2f against %.2f' % (F, i + 1, *(st.fmean(f(r[s]) for s in q) for f in (cross, lat) for r in (B, A))))
    if any(k.startswith('plsustain:') for k in runs):
        print()
        for lim, n in ((P.WIDE, 'C6 sustained load, limit 5.9 s, learned/drain - idle'), (P.LIMIT, '   the same with the limit of 3 s')):
            I, S = P.sustained('idle', lim), P.sustained('learned/drain', lim)
            x = P.interval([(S[s], I[s]) for s in sorted(I)], lambda r: st.fmean(a - b for a, b in r))
            show(n, x, x[1] > 0 if lim == P.WIDE else None, 'tx/s per shard')
            print('   means: idle %.1f, learned/drain %.1f, learned/ideal %.1f' % tuple(st.fmean(P.sustained(a, lim).values()) for a in ('idle', 'learned/drain', 'learned/ideal')))
    if 'plscale:k16/F0/idle' in runs:
        k = 'plscale:k16/F0'
        show('   k = 16 kept, learned/drain', P.kept(k), None)
        for f, n in ((cross, 'cross'), (lat, 'latency'), (in30, 'in 30 s')):
            show(f'   k = 16 {n}, learned/drain - idle', diff(k + '/learned/drain', k + '/idle', f), None)


main()
