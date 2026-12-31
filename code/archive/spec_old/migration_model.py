import json, sys, time
from collections import deque

TX = ('D', 'C', 'M')
def explore(variant):
    init = (((1, 1, 0, 0), (0, 0, 0, 0)), ((0, 0), (0, 0), (0, 0)), (0, 0, 0), ((0, 0), (0, 0), (0, 0)), 0, 0)
    def open_(x, s):
        return any(x[1][i][s] == 1 and not x[3][i][s] for i in (0, 1))
    def ops(x, s, pre):
        sh, vote, dec, app, spent, net = x
        res, bal, rd, lk = sh[s]
        def mk(new=None, v=None, a=None, dsp=0, dn=0):
            S = list(sh); V = [list(t) for t in vote]; A = [list(t) for t in app]
            if new is not None: S[s] = new
            if v: V[v[0]][s] = v[1]
            if a is not None: A[a][s] = 1
            return (tuple(S), tuple(map(tuple, V)), dec, tuple(map(tuple, A)), spent + dsp, net + dn)
        out = []; free = res and not lk
        may = lambda i: variant == 'late' or not app[i][s]
        if s == 0 and not vote[0][0]:
            if may(0) and free and bal - rd >= 1: out.append(('vote-commit D', mk((res, bal, 1, lk), (0, 1))))
            out.append(('vote-abort D', mk(None, (0, 2))))
        if s == 1 and not vote[0][1] and may(0): out.append(('vote-commit D', mk(None, (0, 1))))
        if s == 0 and not vote[1][0]:
            if may(1) and free: out.append(('vote-commit C', mk(None, (1, 1))))
            out.append(('vote-abort C', mk(None, (1, 2))))
        if s == 1 and not vote[1][1] and may(1): out.append(('vote-commit C', mk(None, (1, 1))))
        if s == 0 and not vote[2][0] and res:
            c = pre if variant == 'pre' else x
            _, _, crd, clk = c[0][0]
            ok = {'none': True, 'noref': not crd and not clk}.get(variant, not crd and not clk and not open_(c, 0))
            if ok and may(2): out.append(('vote-commit M', mk((res, bal, rd, 0 if variant in ('nolock', 'none') else 1), (2, 1))))
            out.append(('vote-abort M', mk(None, (2, 2))))
        if s == 1 and not vote[2][1] and may(2): out.append(('vote-commit M', mk(None, (2, 1))))
        if free and bal - rd >= 1 and spent < 2: out.append(('local spend', mk((res, bal - 1, rd, lk), dsp=1)))
        for i in range(3):
            if dec[i] and not app[i][s]:
                if i == 0:
                    if s == 1 or dec[0] == 2: n = (res, bal, 0, lk) if s == 0 else None
                    else:
                        if not rd or not res: out.append(('BAD debit without reservation', None)); continue
                        n = (res, bal - 1, 0, lk)
                    out.append(('apply D', mk(n, a=0)))
                elif i == 1:
                    if s == 0 and dec[1] == 1:
                        if not res: out.append(('BAD credit to an absent account', None)); continue
                        out.append(('apply C', mk((res, bal + 1, rd, lk), a=1)))
                    else: out.append(('apply C', mk(a=1)))
                else:
                    if dec[2] == 2: out.append(('apply M abort', mk((res, bal, rd, 0) if s == 0 else None, a=2)))
                    elif s == 0:
                        out.append(('apply M commit', mk((0, 0, rd, 0), a=2, dn=bal)))
        return out
    def bad(x):
        sh = x[0]
        if any(r[1] < 0 or r[1] < r[2] for r in sh): return 'reservation without cover'
        if sh[0][0] and sh[1][0]: return 'resident twice'
        if sh[0][2] and x[3][0][0]: return 'reservation can never be released'
        if sh[0][3] and x[3][2][0]: return 'freeze can never be released'
        held = sh[0][1] + sh[1][1] + (x[5] if x[3][2][0] and x[2][2] == 1 and not x[3][2][1] else 0)
        if held != 1 + net_without_move(x) - x[4]: return 'value not conserved'
        return None
    seen = {init: None}; q = deque([init]); viol = None; blocks = 0; moved = 0
    def push(y, x, lab):
        nonlocal viol
        if y is None: viol = viol or (x, lab); return
        if y in seen: return
        seen[y] = (x, lab); q.append(y)
        b = bad(y)
        if b and not viol: viol = (y, b)
    while q and not viol:
        x = q.popleft(); sh, vote, dec, app, spent, net = x
        for i in range(3):
            if not dec[i]:
                for d in ((1,) if vote[i] == (1, 1) else ()) + (2,):
                    y = (sh, vote, dec[:i] + (d,) + dec[i+1:], app, spent, net); push(y, x, f'decide {TX[i]} {"commit" if d == 1 else "abort"}')
        if dec[2] == 1 and app[2][0] and not app[2][1]:
            A = [list(t) for t in app]; A[2][1] = 1; moved += 1
            push(((sh[0], (1, net, 0, 0)), vote, dec, tuple(map(tuple, A)), spent, net), x, 'install a in shard 1')
        for s in (0, 1):
            for l1, y in ops(x, s, x):
                push(y, x, f'shard {s}: [{l1}]')
                if y is None or viol: continue
                for l2, z in ops(y, s, x):
                    blocks += 1; push(z, x, f'shard {s}: [{l1}; {l2}]')
    tr = []
    if viol:
        x, lab = viol; tr.append(lab)
        while seen[x]: x, l = seen[x]; tr.append(l)
    return dict(model='migration', variant=variant, states=len(seen), two_op_blocks=blocks, installs=moved, complete=not viol,
                violation=viol[1] if viol else '', trace=tr[::-1], as_expected=(variant == 'exec') == (not viol))
def net_without_move(x):
    _, _, dec, app, _, _ = x
    return (1 if dec[1] == 1 and app[1][0] else 0) - (1 if dec[0] == 1 and app[0][0] else 0)
if __name__ == '__main__':
    ok = True
    for v in ('exec', 'pre', 'nolock', 'noref', 'none', 'late'):
        t = time.time(); r = explore(v); r['sec'] = round(time.time() - t, 2); ok &= r['as_expected']; print(json.dumps(r))
    sys.exit(not ok)
