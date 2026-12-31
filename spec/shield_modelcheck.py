#!/usr/bin/env python3
import itertools
import json
import sys
import time
from collections import deque

PROTOS = ["PBFT", "FAST", "JOLT", "MAJ", "TEE"]
SUITE = {"PBFT", "FAST", "JOLT"}

def quorum(p, n):
    if p in SUITE:
        return (2 * n) // 3 + 1
    if p == "MAJ":
        return n // 2 + 1
    if p == "TEE":
        return (n - 1) // 2 + 1
    raise ValueError(p)

def model_a(n, k, emax, rules, stop_on_violation=True, max_states=30_000_000, symmetry=False):
    f = (n - 1) // 3
    canon = (lambda st: (st[0], tuple(sorted(st[1], key=repr)))) if symmetry else (lambda st: st)
    init_shard = ("PBFT", None, n - f, 0, 0, f, 0)
    init = (0, tuple([init_shard] * k))
    seen = {init}
    q = deque([init])
    viol = None
    trans = 0

    def ok(state):
        return all(sh[6] != 3 for sh in state[1])

    def succ(state):
        e, shards = state
        out = []
        for i, (p, pend, u, x1, x2, b, F) in enumerate(shards):
            ns = u + x1 + x2 + b
            if u > 0:
                out.append(("vote1", i, (p, pend, u - 1, x1 + 1, x2, b, F)))
                out.append(("vote2", i, (p, pend, u - 1, x1, x2 + 1, b, F)))
            qq = quorum(p, ns) if ns > 0 else 1
            if not F & 1 and x1 + b >= qq:
                out.append(("fin1", i, (p, pend, u, x1, x2, b, F | 1)))
            if not F & 2 and x2 + b >= qq:
                out.append(("fin2", i, (p, pend, u, x1, x2, b, F | 2)))
        res = []
        for _, i, sh in out:
            res.append((e, shards[:i] + (sh,) + shards[i + 1:]))
        if e < emax and all(sh[6] != 0 for sh in shards):
            new = []
            for (p, pend, u, x1, x2, b, F) in shards:
                np_ = pend if pend is not None else p
                new.append((np_, None, n - f, 0, 0, f, 0))
            res.append((e + 1, tuple(new)))
        for i, (p, pend, u, x1, x2, b, F) in enumerate(shards):
            for pp in PROTOS:
                adm = True
                if "R1" in rules and pp not in SUITE:
                    adm = False
                if "R2" in rules:
                    adm = False
                if adm and pp != p:
                    res.append((e, shards[:i] + ((pp, pend, u + x1 + x2, 0, 0, b, F),) + shards[i + 1:]))
                adm = not ("R1" in rules and pp not in SUITE)
                if adm and pp != pend:
                    res.append((e, shards[:i] + ((p, pp, u, x1, x2, b, F),) + shards[i + 1:]))
            if "R3" not in rules:
                for cls in ("u", "x1", "x2", "b"):
                    vals = dict(u=u, x1=x1, x2=x2, b=b)
                    if vals[cls] > 0:
                        vals[cls] -= 1
                        res.append((e, shards[:i] + ((p, pend, vals["u"], vals["x1"], vals["x2"], vals["b"], F),) + shards[i + 1:]))
                for j in range(k):
                    if j == i or b == 0:
                        continue
                    pj, pendj, uj, x1j, x2j, bj, Fj = shards[j]
                    for cls in ("u", "x1", "x2"):
                        vj = dict(u=uj, x1=x1j, x2=x2j)
                        if vj[cls] == 0:
                            continue
                        vj[cls] -= 1
                        si = (p, pend, u + 1, x1, x2, b - 1, F)
                        sj = (pj, pendj, vj["u"], vj["x1"], vj["x2"], bj + 1, Fj)
                        lst = list(shards)
                        lst[i], lst[j] = si, sj
                        res.append((e, tuple(lst)))
        if "R4" not in rules:
            tot = k * f
            for split in itertools.product(range(n + 1), repeat=k):
                if sum(split) != tot:
                    continue
                lst = []
                for (p, pend, u, x1, x2, b, F), bb in zip(shards, split):
                    lst.append((p, pend, n - bb, 0, 0, bb, F))
                res.append((e, tuple(lst)))
        return res

    while q:
        s = q.popleft()
        for t in succ(s):
            trans += 1
            t = canon(t)
            if t in seen:
                continue
            seen.add(t)
            if not ok(t):
                viol = t
                if stop_on_violation:
                    return dict(states=len(seen), transitions=trans, violation=str(t))
            q.append(t)
            if len(seen) > max_states:
                return dict(states=len(seen), transitions=trans, violation=None, truncated=True)
    return dict(states=len(seen), transitions=trans, violation=None if viol is None else str(viol),
                truncated=False)

def model_b(n, release_rule, rules, stop_on_violation=True):
    f = (n - 1) // 3
    nx, fx = 2 * n, 2 * f
    hx = nx - fx
    qx = (2 * nx) // 3 + 1
    init = (0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1)
    seen = {init}
    q = deque([init])
    trans = 0

    def certs(s):
        rc, ra = s[7], s[8]
        return rc + fx >= qx, ra + fx >= qx

    def ok(s):
        cc, ac = certs(s)
        return (not (cc and ac)) and s[14] >= 0

    def succ(s):
        (loc, lA, lB, vA, vB, ec, ea, rc, ra, to, dA, dB, aT, aL, bal) = s
        cc, ac = certs(s)
        out = []
        def mk(**kw):
            d = dict(loc=loc, lA=lA, lB=lB, vA=vA, vB=vB, ec=ec, ea=ea, rc=rc, ra=ra, to=to,
                     dA=dA, dB=dB, aT=aT, aL=aL, bal=bal)
            d.update(kw)
            return (d["loc"], d["lA"], d["lB"], d["vA"], d["vB"], d["ec"], d["ea"], d["rc"],
                    d["ra"], d["to"], d["dA"], d["dB"], d["aT"], d["aL"], d["bal"])
        if vA == 0:
            if loc == 0 and lA == 0 and bal >= 1:
                out.append(mk(vA=1, lA=1))
            out.append(mk(vA=2))
        if vB == 0:
            out.append(mk(vB=1, lB=0))
            out.append(mk(vB=2))
        used_e = ec + ea
        if used_e < hx:
            if vA == 1 and vB == 1:
                out.append(mk(ec=ec + 1))
            if vA == 2 or vB == 2 or to == 1:
                out.append(mk(ea=ea + 1))
        used_r = rc + ra
        if used_r < hx and (ec + fx >= qx or rc >= 1):
            out.append(mk(rc=rc + 1))
        if to == 0:
            out.append(mk(to=1))
        if to == 1 and used_r < hx:
            out.append(mk(ra=ra + 1))
        for shard in (0, 1):
            dcur = dA if shard == 0 else dB
            if dcur == 0:
                if cc:
                    out.append(mk(dA=1) if shard == 0 else mk(dB=1))
                if ac:
                    out.append(mk(dA=2) if shard == 0 else mk(dB=2))
        if dA == 1 and aT == 0:
            out.append(mk(aT=1, bal=bal - 1, lA=0))
        if release_rule == "cert":
            if dA == 2 and lA == 1:
                out.append(mk(lA=0))
        else:
            if to == 1 and dA != 1 and lA == 1:
                out.append(mk(lA=0))
        if aL == 0 and bal >= 1:
            if (loc == 0 and lA == 0) or (loc == 1 and lB == 0):
                out.append(mk(aL=1, bal=bal - 1))
        quiescent = (lA == 0 and lB == 0 and (vA == 0 or (aT == 1) or dA == 2))
        if "R5" not in rules or quiescent:
            out.append(mk(loc=1 - loc))
        return out

    while q:
        s = q.popleft()
        for t in succ(s):
            trans += 1
            if t in seen:
                continue
            seen.add(t)
            if not ok(t):
                if stop_on_violation:
                    return dict(states=len(seen), transitions=trans, violation=str(t),
                                n_x=nx, f_x=fx, q_x=qx)
            q.append(t)
    return dict(states=len(seen), transitions=trans, violation=None, n_x=nx, f_x=fx, q_x=qx)


if __name__ == "__main__":
    ALL = {"R1", "R2", "R3", "R4", "R5"}
    results = {"model_A": [], "model_B": []}
    t0 = time.time()
    only = sys.argv[1] if len(sys.argv) > 1 else "all"
    configs_a = [(4, 2, 2), (7, 2, 2), (10, 2, 2), (4, 3, 2)] if only == "all" else [(4, 3, 2)]
    for (n, k, emax) in configs_a:
        sym = k >= 3
        r = model_a(n, k, emax, ALL, symmetry=sym)
        r.update(n=n, k=k, epochs=emax, shield="full")
        results["model_A"].append(r)
        print("A full", r, flush=True)
        for drop in ["R1", "R2", "R3", "R4"]:
            r = model_a(n, k, emax, ALL - {drop}, symmetry=sym)
            r.update(n=n, k=k, epochs=emax, shield=f"full minus {drop}")
            results["model_A"].append(r)
            print("A", drop, r, flush=True)
        r = model_a(n, k, emax, set(), symmetry=sym)
        r.update(n=n, k=k, epochs=emax, shield="none")
        results["model_A"].append(r)
        print("A none", r, flush=True)
    for n in (4, 7, 10):
        for rule in ("cert", "unilateral"):
            r = model_b(n, rule, ALL)
            r.update(n=n, release_rule=rule, shield="full")
            results["model_B"].append(r)
            print("B", rule, "full", r, flush=True)
        r = model_b(n, "cert", ALL - {"R5"})
        r.update(n=n, release_rule="cert", shield="full minus R5")
        results["model_B"].append(r)
        print("B cert -R5", r, flush=True)
    results["wall_seconds"] = time.time() - t0
    with open(f"shield_modelcheck_{only}.json", "w") as fh:
        json.dump(results, fh, indent=2)
