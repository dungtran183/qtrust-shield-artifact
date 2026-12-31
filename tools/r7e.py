#!/usr/bin/env python3
import sys
sys.path.pop(0)
import collections, json, os, random, statistics as st

D = 'results/revision_20261229/r7e/'
runs = collections.defaultdict(dict)
for f in ['capslow', 'caphostile', 'capload', 'caplate', 'capnormal', 'capgate16', 'capgate64']:
    p = D + f + '.jsonl'
    if not os.path.exists(p):
        print('missing', f)
        continue
    for l in open(p):
        r = json.loads(l)
        runs[f + ':' + r['params']['name']][r['params']['seed']] = r


def share(r):
    return 100 * (r['local_in30'] + r['cross_in30']) / r['offered']


def diff(a, b, n=20000):
    A, B = runs[a], runs[b]
    assert sorted(A) == sorted(B) and all(A[s]['offered'] == B[s]['offered'] for s in A), (a, b)
    d = [share(A[s]) - share(B[s]) for s in sorted(A)]
    q = random.Random(7)
    m = sorted(st.fmean(q.choices(d, k=len(d))) for _ in range(n))
    return st.fmean(d), m[int(.025 * n)], m[int(.975 * n) - 1], len(d)


def viol(r):
    return r['S1'] + r['S2'] + r['S3neg'] + r['S3diff'] + (not r['conserve'])


def left(r):
    return r['undecided'] + r['stuck'] + r['mig_open'] + r['open_dst'] + r['one_sided'] + r['pend_cross'] + r['pend_local']


def main():
    print('%-34s %3s %7s %8s %8s %7s' % ('configuration', 'n', 'in 30 s', 'p50 (s)', 'abort %', 'gap (s)'))
    for k in sorted(runs):
        if 'gate' in k:
            continue
        v = list(runs[k].values())
        print('%-34s %3d %7.1f %8.2f %8.1f %7.2f' % (k, len(v), st.fmean(map(share, v)), st.fmean(r['lat_local_p50'] for r in v),
              st.fmean(100 * (r['cross_abort'] + r['expired']) / max(1, r['offered_cross']) for r in v), st.fmean(r['gap_mean'] for r in v)))
    full = [r for k in runs for r in runs[k].values() if k.split('/')[-1] in ('allcap', 'idle') or 'gate' in k]
    good = [r for r in full if r['bad_draws'] == 0]
    b1 = (sum(1 for r in good if viol(r)), sum(1 for r in good if left(r)))
    print('\nB1 runs of allcap %d, good draws %d, with violation %d, with open work %d -> %s; after bad draws: %d violating of %d' % (
        len(full), len(good), *b1, 'met' if b1 == (0, 0) else 'MISSED', sum(1 for r in full if r['bad_draws'] and viol(r)), len(full) - len(good)))

    def claim(name, a, b, low):
        if a not in runs:
            return print(name, a, 'not measured yet')
        m, lo, hi, n = diff(a, b)
        print('%-3s %-28s - %-28s %+6.2f [%+.2f, %+.2f] n=%d margin %g -> %s' % (name, a, b, m, lo, hi, n, low, 'met' if lo > low else 'MISSED'))

    claim('B2', 'capslow:x20/F0.1/allcap', 'capslow:x20/F0.1/off400', 0)
    claim('B3', 'capslow:x20/F0.1/allcap', 'capslow:x20/F0.1/off5000', -2)
    claim('B4', 'capslow:x20/F0/allcap', 'capslow:x20/F0/off5000', -2)
    for k in ['caphostile:switch/x1', 'caphostile:switch/x10', 'capnormal:x1/F0', 'capnormal:x1/F0.1']:
        claim('B5', k + '/allcap', k + '/all400', -2)
    for k in ['caplate:x1', 'caplate:x20']:
        claim('B6', k + '/allcap', k + '/off5000', -2)
    print('\nwithout margin')
    for a, b in [('capslow:x20/F0.1/allcap', 'capslow:x20/F0.1/all400'), ('capslow:x20/F0.1/allcap', 'capslow:x20/F0.1/noR7cap'), ('capslow:x20/F0.1/allcap', 'capslow:x20/F0.1/rota5000'),
                 ('capload:x20/r15/allcap', 'capload:x20/r15/off5000'), ('capload:x20/r30/allcap', 'capload:x20/r30/off5000'), ('capload:x20/r90/allcap', 'capload:x20/r90/off5000'),
                 ('caphostile:switch/x1/allcap', 'caphostile:switch/x1/idle'), ('caphostile:switch/x10/allcap', 'caphostile:switch/x10/idle')]:
        m, lo, hi, n = diff(a, b)
        print('    %-28s - %-28s %+6.2f [%+.2f, %+.2f] n=%d' % (a, b, m, lo, hi, n))


if __name__ == '__main__':
    main()
