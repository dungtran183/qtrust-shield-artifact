#!/usr/bin/env python3
import sys
sys.path.pop(0)
import collections, importlib.util, json, os, statistics as st

here = os.path.dirname(os.path.abspath(__file__))
only_open = sys.argv[2] if len(sys.argv) > 2 and sys.argv[1] == '--open' else None
D = sys.argv[1] if len(sys.argv) > 1 and not only_open else 'results/timers/'
sys.argv = [sys.argv[0], '/nonexistent']
sys.stdout, out = open(os.devnull, 'w'), sys.stdout
sys.path.insert(0, here)
spec = importlib.util.spec_from_file_location('policy', os.path.join(here, 'policy.py'))
P = importlib.util.module_from_spec(spec)
spec.loader.exec_module(P)
sys.stdout = out
load = lambda f: [json.loads(l) for l in open(f)] if os.path.exists(f) else []
if only_open:
    for r in load(only_open):
        if not r['params'].get('ideal') and P.left(r):
            print(r['params']['name'], r['params']['seed'])
    sys.exit()

FILES = ('attack', 'gate16', 'gate64', 'main_a', 'main_b', 'high', 'slow', 'hostile', 'step')
OLD = ('old_a', 'old_b', 'slow_old', 'hostile_old', 'step_old')
runs = collections.defaultdict(dict)
for f in FILES + OLD:
    g = f.replace('_a', '').replace('_b', '').replace('main', '').replace('old', '').strip('_') or 'pl'
    for r in load(os.path.join(D, f + '.jsonl')):
        n = g + ':' + r['params']['name'] + ('' if r['params'].get('xper') else '/old')
        n = n.replace('/x4', '')
        assert r['params']['seed'] not in runs[n], (n, r['params']['seed'])
        runs[n][r['params']['seed']] = r
P.runs.update(runs)
cross, in30, lat, diff = P.cross, P.in30, P.lat, P.diff
edge = lambda r: r['boundary_max']


def show(name, x, ok, unit=''):
    print('%-66s %+8.3f [%+.3f, %+.3f] %s%s' % (name, *x, unit, '' if ok is None else ' -> met' if ok else ' -> MISSED'))


def d1():
    again = {(f, r['params']['name'], r['params']['seed']): r for f in FILES for r in load(os.path.join(D, f + '_7200.jsonl'))}
    full, late = [], 0
    for f in FILES:
        for r in load(os.path.join(D, f + '.jsonl')):
            if r['params'].get('ideal'):
                continue
            if P.left(r) and not r['bad_draws']:
                late += 1
                x = again.get((f, r['params']['name'], r['params']['seed']))
                if x is None:
                    print('   no repetition of', f, r['params']['name'], r['params']['seed'])
                else:
                    if not all(x[q] == r[q] for q in ('offered', 'offered_cross', 'local_in30', 'cross_in30')):
                        print('   the repetition is another run:', f, r['params']['name'], r['params']['seed'])
                    r = x
            full.append(r)
    good = [r for r in full if not r['bad_draws']]
    v, o, m = (sum(1 for r in good if g(r)) for g in (P.viol, P.left, lambda r: r['miss']))
    print('D1 runs %d, good draws %d, violation %d, R5 not met at execution %d, open at the end %d, open after 7200 s %d -> %s; after bad draws %d violating of %d' % (
        len(full), len(good), v, m, late, o, 'met' if v == o == m == 0 else 'MISSED', sum(1 for r in full if r['bad_draws'] and P.viol(r)), len(full) - len(good)))


def main():
    print('%-40s %3s %7s %8s %8s %7s %9s %9s' % ('configuration', 'n', 'cross %', 'mean (s)', 'p95 (s)', 'in 30 s', 'epoch (s)', 'longest'))
    for k in sorted(runs):
        v = list(runs[k].values())
        a = lambda f: st.fmean(map(f, v))
        print('%-40s %3d %7.1f %8.2f %8.2f %7.2f %9.1f %9.1f' % (k, len(v), a(cross), a(lat), a(lambda r: r['lat_p95']), a(in30), a(edge), max(map(edge, v))))
    print()
    d1()
    for F in ('F0', 'F0.1'):
        k = 'pl:k4/' + F
        L, I = k + '/learned', k + '/idle'
        x = diff(L + '/drain', I, lat, 97.5); show(f'D2 {F} latency, learned/drain - idle (97.5%)', x, x[2] < 0)
        x = diff(L + '/drain', I, in30, 97.5); show(f'D2 {F} in 30 s, learned/drain - idle (97.5%)', x, x[1] > -1)
        x = diff(L + '/resubmit', I + '/resubmit', lat, 97.5); show(f'D3 {F} latency, both resubmit (97.5%)', x, x[2] < 0)
        x = diff(L + '/resubmit', I + '/resubmit', in30, 97.5); show(f'D3 {F} in 30 s, both resubmit (97.5%)', x, x[1] > -1)
        x = P.kept(k); show(f'D4 {F} kept, learned/drain', x, x[1] >= (0.8 if F == 'F0' else 0.6))
        for a in ('idle', 'learned/drain'):
            x = diff(f'{k}/{a}', f'{k}/{a}/old', lat); show(f'D5 {F} latency, {a}, new - old timers', x, x[2] < (0 if F == 'F0.1' else 0.1))
            x = diff(f'{k}/{a}', f'{k}/{a}/old', in30); show(f'D5 {F} in 30 s, {a}, new - old timers', x, x[1] > (0 if F == 'F0.1' else -1))
        show(f'   {F} latency, old timers, learned/drain - idle (97.5%)', diff(L + '/drain/old', I + '/old', lat, 97.5), None)
        d = sorted(b - a for a, b in P.paired(I, L + '/drain', lat))
        print('   %s learned/drain - idle: lower in %d of %d windows, median %.3f, from %.3f to %.3f' % (F, sum(x < 0 for x in d), len(d), st.median(d), d[0], d[-1]))
    k = 'high:k4/F0.1'
    show('   high load F0.1 latency, learned/drain - idle (97.5%)', diff(k + '/learned/drain', k + '/idle', lat, 97.5), None)
    show('   high load F0.1 in 30 s, learned/drain - idle (97.5%)', diff(k + '/learned/drain', k + '/idle', in30, 97.5), None)
    for n, a in (('slow:x20/F0.1/allcap', '20 times the delay'), ('hostile:switch/x10/allcap', 'switch in every block, 10 times')):
        x = diff(n, n + '/old', in30); show(f'D6 F0.1 in 30 s, {a}, new - old timers', x, x[1] > -2)
    for n, a in (('step:step10/F0.1/all', 'ten times slower from 60 s on'), ('step:step10-noepoch/F0.1/all', 'the same without an epoch boundary')):
        show(f'   F0.1 in 30 s, {a}, new - old timers', diff(n, n + '/old', in30), None)
        show(f'   F0.1 latency, {a}, new - old timers', diff(n, n + '/old', lat), None)


main()
