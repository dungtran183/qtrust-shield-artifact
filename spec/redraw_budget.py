import json, math, random, sys
def lC(a, b): return -math.inf if b < 0 or b > a else math.lgamma(a+1) - math.lgamma(b+1) - math.lgamma(a-b+1)
def pmf(N, K, n, x): return math.exp(lC(K, x) + lC(N-K, n-x) - lC(N, n)) if 0 <= x <= min(K, n) and n-x <= N-K else 0.0
def tail(N, K, n, b): return math.fsum(pmf(N, K, n, x) for x in range(b, min(K, n)+1))
def joint(N, K, n, b): return math.fsum(pmf(N, K, n, x) * tail(N-n, K-x, n, b) for x in range(b, min(K, n)+1))
def bounds(k, n, K):
    N, b = k*n, -(-n//3); p1 = tail(N, K, n, b)
    return k*p1 - k*(k-1)/2*joint(N, K, n, b), k*p1
def budget(k, n, target):
    lo, hi = 0, k*n//3
    while lo < hi:
        m = (lo+hi+1)//2
        if bounds(k, n, m)[1] <= target: lo = m
        else: hi = m-1
    return lo
out = dict(certified=[], grinding=[])
for k, n in ((64, 64), (16, 64), (64, 128)):
    for tgt in (1e-6, 1e-9):
        for rho in (0, 1, 3, 9, 99):
            K = budget(k, n, tgt/(1+rho)); out['certified'].append(dict(k=k, n=n, target=tgt, rho=rho, K=K, F=K/(k*n), bound=(1+rho)*bounds(k, n, K)[1]))
        K = budget(k, n, tgt); l, u = bounds(k, n, K)
        out['grinding'].append(dict(k=k, n=n, target=tgt, K=K, bad_draw_lower=l, bad_draw_upper=u,
            draws_half_min=math.log(.5)/math.log1p(-u), draws_half_max=math.log(.5)/math.log1p(-l), q=2*n//3+1, fork_threshold=2*(2*n//3+1)-n, bad_threshold=-(-n//3)))
rnd = random.Random(20261228); k, n = 16, 64; N = k*n; K = 165; l, u = bounds(k, n, K); D = 50; runs = 1500; hit = 0
import itertools
for _ in range(runs):
    for _ in range(D):
        c = [0]*k
        for v in rnd.sample(range(N), K): c[v//n] += 1
        if max(c) >= -(-n//3): hit += 1; break
out['attacker_mc'] = dict(k=k, n=n, K=K, draws=D, runs=runs, observed=hit/runs, exact_lower=1-(1-l)**D, exact_upper=1-(1-u)**D, union=min(1, D*u), seed=20261228)
json.dump(out, open(sys.argv[1], 'w'), indent=1); print(json.dumps(out['grinding'][:3], indent=0)); print(out['attacker_mc'])
for r in out['certified']:
    if r['k'] == 64 and r['n'] == 64: print(r['target'], r['rho'], r['K'], f"{100*r['F']:.2f}%", f"{r['bound']:.3g}")
import fractions
b6 = -(-6//3); hit = sum(math.comb(2, x)*math.comb(10, 6-x) for x in range(b6, 3)); p = 2*fractions.Fraction(hit, math.comb(12, 6))
assert p == fractions.Fraction(5, 11) and abs(bounds(2, 6, 2)[1] - 5/11) < 1e-12; print('n=6, k=2, K=2: Pr[some shard has n/3 or more] =', p)
