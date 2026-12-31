#!/usr/bin/env python3
import sys
sys.path.pop(0)
import contextlib, importlib.util, io, json, os, re, statistics as st
from concurrent.futures import ProcessPoolExecutor

here = os.path.dirname(os.path.abspath(__file__))
DA, DC, DB = 'results/policy/', 'results/policy_fix/', 'results/revision_20261229/r7e/'


def module(name, arg=None):
    old = sys.argv
    sys.argv = [name] + ([arg] if arg else [])
    sys.path.insert(0, here)
    spec = importlib.util.spec_from_file_location(name + (arg or '').replace('/', '_'), os.path.join(here, name + '.py'))
    m = importlib.util.module_from_spec(spec)
    with contextlib.redirect_stdout(io.StringIO()):
        spec.loader.exec_module(m)
    sys.argv = old
    return m


A, C, B = module('policy', DA), module('policy', DC), module('r7e')
load = lambda f: [json.loads(l) for l in open(f)]


def fmt(x, d):
    s = f'{x:.{d}f}'
    return s.replace('-', '$-$') if float(s) else f'{0:.{d}f}'


ci = lambda z, d: f'[{fmt(z[1], d)}, {fmt(z[2], d)}]'
val = lambda z, d: f'{fmt(z[0], d)} {ci(z, d)}'


def job(a):
    m = dict(A=A, C=C)[a[0]]
    if a[1] == 'diff':
        return m.diff(a[2], a[3], dict(cross=m.cross, lat=m.lat, in30=m.in30)[a[4]], a[5])
    if a[1] == 'kept':
        z = m.kept(a[2], a[3], a[4])
        return tuple(100 * x for x in z)
    I, S = m.sustained('idle', a[2]), m.sustained('learned/drain', a[2])
    return m.interval([(S[s], I[s]) for s in sorted(I)], lambda r: st.fmean(x - y for x, y in r))


def main():
    M, tex = {}, {}
    F, U = ('F0', 'F0.1'), {'F0': '', 'F0.1': 'F'}
    k = {f: f'plmain:k4/{f}/' for f in F}
    jobs = {}
    for c in 'AC':
        for f in F:
            jobs |= {(c, 'ix', f): (c, 'diff', k[f] + 'learned/ideal', k[f] + 'idle', 'cross', 95), (c, 'il', f): (c, 'diff', k[f] + 'learned/ideal', k[f] + 'idle', 'lat', 95),
                     (c, 'dl', f): (c, 'diff', k[f] + 'learned/drain', k[f] + 'idle', 'lat', 97.5), (c, 'dg', f): (c, 'diff', k[f] + 'learned/drain', k[f] + 'idle', 'in30', 97.5),
                     (c, 'kd', f): (c, 'kept', k[f][:-1], 'learned', 'drain'), (c, 'cx', f): (c, 'diff', k[f] + 'clpa/drain', k[f] + 'idle', 'cross', 95),
                     (c, 'rl', f): (c, 'diff', k[f] + 'learned/resubmit', k[f] + 'idle/resubmit', 'lat', 97.5), (c, 'rg', f): (c, 'diff', k[f] + 'learned/resubmit', k[f] + 'idle/resubmit', 'in30', 97.5)}
        jobs |= {(c, 's', 3): (c, 'sus', 3.0), (c, 's', 6): (c, 'sus', 5.9)}
    for f in F:
        jobs |= {('C', 'kr', f): ('C', 'kept', k[f][:-1], 'learned', 'refuse'), ('C', 'kc', f): ('C', 'kept', k[f][:-1], 'clpa', 'drain'),
                 ('C', 'pg', f): ('C', 'diff', k[f] + 'poisoned/drain', k[f] + 'idle', 'in30', 95), ('C', 'cg', f): ('C', 'diff', k[f] + 'clpa/drain', k[f] + 'idle', 'in30', 95),
                 ('C', 'nl', f): ('C', 'diff', k[f] + 'learned/resubmit', k[f] + 'learned/resubmit-strict', 'lat', 95), ('C', 'ng', f): ('C', 'diff', k[f] + 'learned/resubmit', k[f] + 'learned/resubmit-strict', 'in30', 95),
                 ('C', 'ol', f): ('C', 'diff', k[f] + 'learned/drain', k[f] + 'learned/drain-strict', 'lat', 95)}
        h = f'plhigh:k4/{f}/'
        jobs |= {('C', 'hl', f): ('C', 'diff', h + 'learned/drain', h + 'idle', 'lat', 97.5), ('C', 'hk', f): ('C', 'kept', h[:-1], 'learned', 'drain')}
    jobs |= {('C', '16k', 'F0'): ('C', 'kept', 'plscale:k16/F0', 'learned', 'drain'), ('C', '16x', 'F0'): ('C', 'diff', 'plscale:k16/F0/learned/drain', 'plscale:k16/F0/idle', 'cross', 95)}
    with ProcessPoolExecutor(6) as ex:
        R = dict(zip(jobs, ex.map(job, jobs.values())))

    met = {}
    for c in 'AC':
        for f in F:
            met |= {(c, 2, f): R[c, 'ix', f][2] < 0 and R[c, 'il', f][2] < 0, (c, '3l', f): R[c, 'dl', f][2] < 0, (c, '3g', f): R[c, 'dg', f][1] > -1, (c, 4, f): R[c, 'kd', f][1] >= (80 if f == 'F0' else 60),
                    (c, 5, f): R[c, 'cx', f][2] < 0, (c, '7l', f): R[c, 'rl', f][2] < 0, (c, '7g', f): R[c, 'rg', f][1] > -1}
        met |= {(c, 6, 3): R[c, 's', 3][1] > 0, (c, 6, 6): R[c, 's', 6][1] > 0}
    met['C', 8, 'F0'] = R['C', 'nl', 'F0'][2] < 0 and R['C', 'ng', 'F0'][1] > 0
    missed = {x for x, v in met.items() if not v}
    assert missed == {('A', '3g', 'F0'), ('A', '7l', 'F0'), ('A', '7g', 'F0'), ('A', '7l', 'F0.1'), ('A', '7g', 'F0.1'), ('A', 6, 3), ('C', '3l', 'F0.1'), ('C', 6, 3)}, missed

    for c, m, d in (('A', A, DA), ('C', C, DC)):
        sh = [r for n in m.runs if '/ideal' not in n for r in m.runs[n].values()]
        assert not any(m.viol(r) or r['miss'] or r['bad_draws'] for r in sh)
        M |= {f'Pl{c}Shield': f'{len(sh):,}', f'Pl{c}Open': sum(1 for r in sh if m.left(r)), f'Pl{c}Runs': f'{sum(map(len, m.runs.values())):,}'}
    gate = load(DC + 'lockgate.jsonl')
    assert not any(C.viol(r) or r['miss'] or r['bad_draws'] or C.left(r) for r in gate)
    again = load(DC + 'plhigh_7200.jsonl')
    assert not any(C.viol(r) or C.left(r) for r in again) and len(again) == M['PlCOpen']
    same = [all(r[q] == C.runs['plhigh:' + r['params']['name']][r['params']['seed']][q] for q in ('offered', 'offered_cross', 'local_in30', 'cross_in30')) for r in again]
    assert same.count(False) == 1 and all('/poisoned/' in r['params']['name'] for r, x in zip(again, same) if not x)
    M |= dict(PlGate=len(gate), PlCAll=f"{int(M['PlCRuns'].replace(',', '')) + len(gate):,}", PlCShieldAll=f"{int(M['PlCShield'].replace(',', '')) + len(gate):,}")
    rep = load('results/policy_fix_diag/repeat_120.jsonl')
    dif = {p: [any(r[q] != C.runs['plmain:' + r['params']['name']][r['params']['seed']].get(q) for q in r if q != 'wall_s') for r in rep if f'/{p}/' in r['params']['name']] for p in ('learned', 'poisoned')}
    M |= dict(PlRepL=len(dif['learned']), PlRepLDiff=sum(dif['learned']), PlRepP=len(dif['poisoned']), PlRepPDiff=sum(dif['poisoned']))
    assert not M['PlRepLDiff']

    mean = lambda n, f, d, m=C: fmt(st.fmean(map(f, m.runs[n].values())), d)
    row = lambda lab, arm: f'{lab} & ' + ' & '.join(f'{mean(k[f] + arm, C.cross, 1)} & {mean(k[f] + arm, C.lat, 2)} & {mean(k[f] + arm, C.in30, 1)}' for f in F) + r' \\'
    tex['place'] = '\n'.join([row('no migration', 'idle'), row('CLPA, ideal', 'clpa/ideal'), row('CLPA, lock', 'clpa/drain'), row('learned, ideal', 'learned/ideal'), row('learned, refuse', 'learned/refuse'),
                              row('learned, lock', 'learned/drain'), row('poisoned, lock', 'poisoned/drain'), '\\midrule\n\\multicolumn{7}{@{}l}{\\emph{clients submit aborted transactions again}} \\\\',
                              row('no migration', 'idle/resubmit'), row('learned, lock', 'learned/resubmit'), row('learned, lock, first check', 'learned/resubmit-strict')])
    for f in F:
        u = U[f]
        for t, a in (('Idle', 'idle'), ('Ideal', 'learned/ideal'), ('Lock', 'learned/drain'), ('Ref', 'learned/refuse'), ('Poi', 'poisoned/drain'), ('RIdle', 'idle/resubmit'), ('RLock', 'learned/resubmit'), ('ROld', 'learned/resubmit-strict'), ('Clpa', 'clpa/drain')):
            M |= {f'Pl{t}X{u}': mean(k[f] + a, C.cross, 1), f'Pl{t}Lat{u}': mean(k[f] + a, C.lat, 2), f'Pl{t}G{u}': mean(k[f] + a, C.in30, 1)}
        for t, j, d in (('Kept', 'kd', 1), ('KeptRef', 'kr', 1), ('KeptClpa', 'kc', 1), ('DL', 'dl', 2), ('DG', 'dg', 2), ('RL', 'rl', 2), ('RG', 'rg', 2), ('NL', 'nl', 2), ('NG', 'ng', 2), ('OL', 'ol', 2), ('PG', 'pg', 1), ('CG', 'cg', 1), ('HL', 'hl', 2), ('HKept', 'hk', 1)):
            M |= {f'Pl{t}{u}': fmt(R['C', j, f][0], d), f'Pl{t}Abs{u}': fmt(abs(R['C', j, f][0]), d), f'Pl{t}CI{u}': ci(R['C', j, f], d)}
    lt = lambda a, f: {s: r['lat_mean'] for s, r in C.runs[k[f] + a].items()}
    d = {s: lt('learned/drain', 'F0.1')[s] - v for s, v in lt('idle', 'F0.1').items()}
    M |= dict(PlSilLower=sum(v < 0 for v in d.values()), PlSilN=len(d), PlSilMed=fmt(st.median(d.values()), 2))
    e = {s: lt('learned/drain', 'F0.1')[s] - v for s, v in lt('learned/drain-strict', 'F0.1').items()}
    top = sorted(d, key=lambda s: -abs(d[s]))[:2]
    assert set(top) == set(sorted(e, key=lambda s: -abs(e[s]))[:2]) and min(d[s] for s in top) < -5 and max(d[s] for s in top) > 5
    out = [C.runs[k['F0.1'] + 'learned/drain'][s]['outage_max'] for s in top]
    M |= dict(PlOldMed=fmt(st.median(e.values()), 2), PlOutLo=fmt(min(out), 0), PlOutHi=fmt(max(out), 0), PlLatPct=fmt(-100 * R['C', 'dl', 'F0'][0] / st.fmean(lt('idle', 'F0').values()), 0))
    M |= {'PlSixK': fmt(R['C', '16k', 'F0'][0], 1), 'PlSixKCI': ci(R['C', '16k', 'F0'], 1), 'PlSixX': fmt(-R['C', '16x', 'F0'][0], 1)}
    for t, lim in (('Wide', 5.9), ('Tight', 3.0)):
        z = R['C', 's', 6 if t == 'Wide' else 3]
        M |= {f'PlSus{t}': fmt(z[0], 1), f'PlSus{t}CI': ci(z, 1), f'PlSus{t}Idle': fmt(st.fmean(C.sustained('idle', lim).values()), 1), f'PlSus{t}Lock': fmt(st.fmean(C.sustained('learned/drain', lim).values()), 1)}

    ok = lambda *x: 'met' if all(met[y] for y in x) else r'\textbf{missed}'
    t = []
    for lab, j, dd, key in (('2: cross share, ideal (points)', 'ix', 1, None), ('2: latency, ideal (s)', 'il', 2, None), ('3: latency, lock (s)', 'dl', 2, '3l'), ('3: in time, lock (points, margin $-1$)', 'dg', 2, '3g'),
                            ('4: gain kept, lock (\\%, margins 80, 60)', 'kd', 1, 4), ('5: cross share, CLPA, lock (points)', 'cx', 1, 5), ('7: latency, lock, resubmission (s)', 'rl', 2, '7l'), ('7: in time, lock, resubmission (points, margin $-1$)', 'rg', 2, '7g')):
        for f in F:
            t.append((lab if f == 'F0' else '') + f" & {'0' if f == 'F0' else '10'}\\% & " + ' & '.join(f'{val(R[c, j, f], dd)} & {ok((c, key or 2, f))}' for c in 'AC') + r' \\')
    t.append('6: sustained load, limit 3\\,s (tx/s) & 0\\% & ' + f"{val(R['A', 's', 3], 1)} & {ok(('A', 6, 3))} & {val(R['C', 's', 3], 1)} & no claim \\\\")
    t.append('6: sustained load, limit 5.9\\,s (tx/s) & 0\\% & ' + f"{val(R['A', 's', 6], 1)} & no claim & {val(R['C', 's', 6], 1)} & {ok(('C', 6, 6))} \\\\")
    for lab, j, dd in (('8: latency, new minus first check, resubmission (s)', 'nl', 2), ('8: in time, new minus first check, resubmission (points)', 'ng', 2)):
        for f in F:
            t.append((lab if f == 'F0' else '') + f" & {'0' if f == 'F0' else '10'}\\% & -- & -- & {val(R['C', j, f], dd)} & {ok(('C', 8, 'F0')) if f == 'F0' else 'no claim'} \\\\")
    tex['placeclaims'] = '\n'.join(t)
    p95 = lambda r: r['lat_p95']
    tex['sustainpl'] = '\n'.join(f'{q} & ' + ' & '.join(f"{mean(f'plsustain:r{q}/{a}', C.lat, 2)} & {mean(f'plsustain:r{q}/{a}', p95, 1)}" for a in ('idle', 'learned/drain', 'learned/ideal')) + r' \\' for q in range(5, 45, 5))

    s = lambda n: fmt(st.fmean(map(B.share, B.runs[n].values())), 1) if n in B.runs else '--'
    arms = ('off400', 'all400', 'off5000', 'rota5000', 'noR7cap', 'allcap')
    t = []
    for lab, f, n in (('20 times slower', '0', 'capslow:x20/F0'), ('', '10', 'capslow:x20/F0.1'), ('\\quad 15\\,tx/s', '10', 'capload:x20/r15'), ('\\quad 30\\,tx/s', '10', 'capload:x20/r30'), ('\\quad 90\\,tx/s', '10', 'capload:x20/r90'), ('\\quad late leaders', '10', 'caplate:x20'),
                      ('Switch in every block', '10', 'caphostile:switch/x1'), ('\\quad 10 times slower', '10', 'caphostile:switch/x10'), ('Normal delay', '0', 'capnormal:x1/F0'), ('', '10', 'capnormal:x1/F0.1'), ('\\quad late leaders', '10', 'caplate:x1')):
        t.append(f'{lab} & {f}\\% & ' + ' & '.join(s(f'{n}/{a}') for a in arms) + r' \\')
    tex['cap'] = '\n'.join(t)
    x = 'capslow:x20/F0.1/'
    for u, a, b in (('Old', x + 'allcap', x + 'off400'), ('Big', x + 'allcap', x + 'off5000'), ('NoR', x + 'allcap', x + 'noR7cap'), ('Host', 'caphostile:switch/x10/allcap', 'caphostile:switch/x10/all400'), ('HostIdle', 'caphostile:switch/x10/allcap', 'caphostile:switch/x10/idle')):
        z = B.diff(a, b)
        M |= {f'Cap{u}D': fmt(z[0], 1), f'Cap{u}DAbs': fmt(abs(z[0]), 1), f'Cap{u}CI': ci(z, 1)}
    low = [B.diff(a, b)[1] for a, b in [('capslow:x20/F0/allcap', 'capslow:x20/F0/off5000')] + [(n + '/allcap', n + '/all400') for n in ('caphostile:switch/x1', 'caphostile:switch/x10', 'capnormal:x1/F0', 'capnormal:x1/F0.1')] + [(n + '/allcap', n + '/off5000') for n in ('caplate:x1', 'caplate:x20')]]
    assert min(low) > -2
    full = [r for n in B.runs for r in B.runs[n].values() if n.split('/')[-1] in ('allcap', 'idle') or 'gate' in n]
    good = [r for r in full if not r['bad_draws']]
    op = [r for r in good if B.left(r)]
    assert not any(map(B.viol, good)) and {r['params']['seed'] for r in op} == {1020}
    dg = [r for f in ('diag_allcap', 'diag_off5000') for r in load(f'results/revision_20261229/r7e_diag/{f}.jsonl')]
    assert not any(B.viol(r) or B.left(r) for r in dg)
    M |= dict(CapRuns=f'{sum(map(len, B.runs.values())):,}', CapFull=f'{len(full):,}', CapOpen=len(op), CapBad=len(full) - len(good), CapBadViol=sum(1 for r in full if r['bad_draws'] and B.viol(r)), CapLow=fmt(-min(low), 1),
              CapAll=s(x + 'allcap'), CapOff=s(x + 'off400'), CapFix=s(x + 'all400'), CapBig=s(x + 'off5000'), CapRota=s(x + 'rota5000'), CapNoR=s(x + 'noR7cap'), CapHost=s('caphostile:switch/x10/allcap'), CapHostFix=s('caphostile:switch/x10/all400'), CapHostIdle=s('caphostile:switch/x10/idle'))
    T = module('timers')
    P = 'pl:k4/'
    full = [r for g in T.FILES for r in load(f'results/timers/{g}.jsonl') if not r['params'].get('ideal')]
    good = [r for r in full if not r['bad_draws']]
    assert not any(T.P.viol(r) or r['miss'] or T.P.left(r) for r in good)
    a4 = {'F0': 0.8, 'F0.1': 0.6}
    td = {}
    for f in F:
        i, l = f'{P}{f}/idle', f'{P}{f}/learned/drain'
        ri, rl = f'{P}{f}/idle/resubmit', f'{P}{f}/learned/resubmit'
        td |= {('l', f): T.diff(l, i, T.lat, 97.5), ('g', f): T.diff(l, i, T.in30, 97.5), ('rl', f): T.diff(rl, ri, T.lat, 97.5), ('rg', f): T.diff(rl, ri, T.in30, 97.5), ('k', f): tuple(100 * x for x in T.P.kept(f'{P}{f}')),
               ('il', f): T.diff(i, i + '/old', T.lat), ('ig', f): T.diff(i, i + '/old', T.in30), ('ll', f): T.diff(l, l + '/old', T.lat), ('lg', f): T.diff(l, l + '/old', T.in30),
               ('ol', f): T.diff(l + '/old', i + '/old', T.lat, 97.5), ('og', f): T.diff(l + '/old', i + '/old', T.in30, 97.5)}
        assert td['l', f][2] < 0 and td['g', f][1] > -1 and td['rl', f][2] < 0 and td['rg', f][1] > -1 and td['k', f][1] >= 100 * a4[f] and td['ol', f][2] < 0
        assert all(td[q, f][2] < (0 if f == 'F0.1' else 0.1) for q in ('il', 'll')) and all(td[q, f][1] > (0 if f == 'F0.1' else -1) for q in ('ig', 'lg'))
    same = [T.runs[f'{P}F0/{a}'][s]['lat_mean'] == r['lat_mean'] for a in ('idle', 'learned/drain') for s, r in T.runs[f'{P}F0/{a}/old'].items()]
    net = {n: T.diff(x, x + '/old', T.in30) for n, x in (('Slow', 'slow:x20/F0.1/allcap'), ('Host', 'hostile:switch/x10/allcap'), ('Step', 'step:step10/F0.1/all'), ('StepNo', 'step:step10-noepoch/F0.1/all'))}
    assert net['Slow'][1] > -2 and net['Host'][1] > -2 and net['Step'][2] < 0
    for f in F:
        u = U[f]
        for n, q, dd in (('L', 'l', 2), ('G', 'g', 2), ('RL', 'rl', 2), ('RG', 'rg', 2), ('K', 'k', 1), ('IL', 'il', 2), ('IG', 'ig', 2), ('LL', 'll', 2), ('LG', 'lg', 2), ('OL', 'ol', 2), ('OG', 'og', 2)):
            M |= {f'Tm{n}{u}': fmt(td[q, f][0], dd), f'Tm{n}Abs{u}': fmt(abs(td[q, f][0]), dd), f'Tm{n}CI{u}': ci(td[q, f], dd)}
    ta = lambda n, g, d: fmt(st.fmean(map(g, T.runs[n].values())), d)
    longest = lambda n, d=0: fmt(max(map(T.edge, T.runs[n].values())), d)
    for n, z in net.items():
        M |= {f'Tm{n}D': fmt(z[0], 1), f'Tm{n}Abs': fmt(abs(z[0]), 1), f'Tm{n}CI': ci(z, 1)}
    X = P + 'F0.1/'
    dw = [b - a for a, b in T.P.paired(X + 'idle', X + 'learned/drain', T.lat)]
    ip, pp = T.runs[X + 'idle'], T.runs[X + 'poisoned/drain']
    assert all(pp[s]['offered'] == ip[s]['offered'] for s in pp)
    poi = T.P.interval([(T.in30(pp[s]), T.in30(ip[s])) for s in sorted(pp)], lambda r: st.fmean(x - y for x, y in r))
    h = 'high:k4/F0.1'
    M |= dict(TmRuns=f"{sum(map(len, T.runs.values())):,}", TmShield=f'{len(full):,}', TmBad=len(full) - len(good), TmBadViol=sum(1 for r in full if r['bad_draws'] and T.P.viol(r)), TmLower=sum(x < 0 for x in dw), TmN=len(dw), TmMed=fmt(st.median(dw), 2),
              TmIdleOld=ta(X + 'idle/old', T.lat, 2), TmIdleNew=ta(X + 'idle', T.lat, 2), TmLockOld=ta(X + 'learned/drain/old', T.lat, 2), TmLockNew=ta(X + 'learned/drain', T.lat, 2),
              TmEdgeOld=fmt(max(T.edge(r) for a in ('idle', 'learned/drain') for r in T.runs[X + a + '/old'].values()), 0), TmEdgeNew=fmt(max(T.edge(r) for a in ('idle', 'learned/drain') for r in T.runs[X + a].values()), 0),
              TmStepOld=ta('step:step10/F0.1/all/old', T.in30, 1), TmStepNew=ta('step:step10/F0.1/all', T.in30, 1), TmHighL=fmt(T.diff(h + '/learned/drain', h + '/idle', T.lat, 97.5)[0], 2), TmHighLAbs=fmt(-T.diff(h + '/learned/drain', h + '/idle', T.lat, 97.5)[0], 2), TmHighLCI=ci(T.diff(h + '/learned/drain', h + '/idle', T.lat, 97.5), 2),
              TmSame=sum(same), TmSameN=len(same), TmPoiG=fmt(poi[0], 1), TmPoiCI=ci(poi, 1))
    p95 = lambda r: r['lat_p95']
    t = []
    for lab, a in (('no migration', 'idle'), ('learned, lock', 'learned/drain')):
        t.append(f'{lab} & ' + ' & '.join(f"{ta(X + a + o, T.lat, 2)} & {ta(X + a + o, T.in30, 1)} & {longest(X + a + o)}" for o in ('/old', '')) + r' \\')
    tex['timers'] = '\n'.join(t)
    t = []
    for lab, q, dd in (('D2: latency, learned with lock minus no migration (s)', 'l', 2), ('D2: in time (points, margin $-1$)', 'g', 2), ('D3: latency, resubmission (s)', 'rl', 2), ('D3: in time, resubmission (points, margin $-1$)', 'rg', 2),
                       ('D4: gain kept (\\%, margins 80, 60)', 'k', 1), ('D5: latency, no migration, new minus old (s)', 'il', 2), ('D5: in time, no migration, new minus old (points)', 'ig', 2),
                       ('D5: latency, learned with lock, new minus old (s)', 'll', 2), ('D5: in time, learned with lock, new minus old (points)', 'lg', 2)):
        t.append(f"{lab} & {val(td[q, 'F0'], dd)} & {val(td[q, 'F0.1'], dd)} & met \\\\")
    t.append(f"D6: in time, 20 times the delay, new minus old (points, margin $-2$) & -- & {val(net['Slow'], 2)} & met \\\\")
    t.append(f"D6: in time, switch in every block at 10 times the delay (points, margin $-2$) & -- & {val(net['Host'], 2)} & met \\\\")
    t.append('\\midrule')
    t.append(f"latency, learned with lock minus no migration, old timeouts (s) & {val(td['ol', 'F0'], 2)} & {val(td['ol', 'F0.1'], 2)} & no claim \\\\")
    t.append(f"in time, network slows down tenfold at 60\\,s, new minus old (points) & -- & {val(net['Step'], 1)} & no claim \\\\")
    t.append(f"the same without an epoch boundary (points) & -- & {val(net['StepNo'], 1)} & no claim \\\\")
    tex['timerclaims'] = '\n'.join(t)
    used = set(re.findall(r'\\newcommand\{\\N(\w+)\}', open('gen/macros.tex').read()))
    assert not used & set(M), used & set(M)
    assert all(re.fullmatch('[A-Za-z]+', q) for q in M)
    tex['macros_place'] = '\n'.join(f'\\newcommand{{\\N{q}}}{{{v}}}' for q, v in M.items())
    for n, body in tex.items():
        open(f'gen/{n}.tex', 'w').write('% generated by tools/placement.py\n' + body + '\n')


if __name__ == '__main__':
    main()
