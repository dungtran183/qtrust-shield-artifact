package main

import "math"

func (s *Sim) free(a, sh int32) bool {
	return (int32(s.home[a]) == sh || s.p.Ideal) && s.frozen[a] < 0 && s.drain[a] < 0
}

func (s *Sim) stale(t float64, tx int32) bool {
	x := &s.txs[tx]
	if x.epoch >= s.epoch {
		return false
	}
	if x.vS == dNone && x.vD == dNone && x.apS == dNone && x.apD == dNone {
		x.vS, x.vD = dAbort, dAbort
		if x.t0 >= 10 && x.t0 <= s.p.Dur {
			s.res.Expired++
		}
		if !x.mig {
			s.resubmit(t, tx)
		}
	}
	return true
}

func (s *Sim) command(sh, h int32, anc map[int32]bool) (Cmd, bool) {
	if s.now < 5 || s.now > s.p.Dur {
		return Cmd{}, false
	}
	other := func() int {
		if s.proto[sh] == pJolt {
			return pPBFT
		}
		return pJolt
	}
	switch s.p.Attack {
	case "weak-quorum":
		if s.ctlDone < s.p.K || s.p.Rules.FilterOnly {
			s.ctlDone++
			return Cmd{k: kSwitch, p: pMajority, t0: s.now}, true
		}
	case "move":
		if sh != 0 {
			for _, id := range s.mem[sh] {
				if s.vals[id].byz {
					return Cmd{k: kMove, a: id}, true
				}
			}
		}
	case "redraw":
		return Cmd{k: kRedraw}, sh == 0
	case "storm-switch":
		return Cmd{k: kSwitch, p: other(), t0: s.now}, true
	case "storm-all":
		if sh == 0 && s.r.f() < 0.5 {
			return Cmd{k: kRedraw}, true
		}
		return Cmd{k: kSwitch, p: other(), t0: s.now}, true
	case "havoc":
		if s.r.f() < 0.3 {
			switch s.r.n(3) {
			case 0:
				return Cmd{k: kSwitch, p: s.r.n(4), t0: s.now}, true
			case 1:
				return Cmd{k: kMove, a: s.mem[sh][s.r.n(s.p.N)]}, sh != 0
			case 2:
				return Cmd{k: kRedraw}, true
			}
		}
	}
	for _, c := range s.cmdq[sh] {
		if !anc[c.id] && !(c.k == kSwitch && !s.ckpt(h)) {
			return c, true
		}
	}
	return Cmd{}, false
}

func (s *Sim) ckpt(h int32) bool { return s.p.Ckpt == 0 || h%int32(s.p.Ckpt) == 0 }

func (s *Sim) drop(sh, id int32) {
	q := s.cmdq[sh]
	for i := range q {
		if q[i].id == id && id != 0 {
			s.cmdq[sh] = append(append([]Cmd(nil), q[:i]...), q[i+1:]...)
			return
		}
	}
}
func (s *Sim) dropMig(sh, id int32) {
	q := s.migq[sh]
	for i := range q {
		if q[i] == id {
			s.migq[sh] = append(append([]int32(nil), q[:i]...), q[i+1:]...)
			return
		}
	}
}

func (s *Sim) newMig(sh, a int32) int32 { return s.newMigTo(sh, a, s.r.n(s.p.K-1)) }
func (s *Sim) newMigTo(sh, a int32, d int) int32 {
	if d >= int(sh) {
		d++
	}
	s.txs = append(s.txs, Tx{t0: s.now, src: int16(sh), dst: int16(d), a: a, b: a, crossed: true, mig: true, tLock: -1, epoch: s.epoch})
	return int32(len(s.txs) - 1)
}

func (s *Sim) migTargets(sh int32, b *Block, anc map[Op]bool) []int32 {
	want := s.migq[sh]
	if s.now < 5 || s.now > s.p.Dur || s.p.K < 2 {
		return want
	}
	pick := int32(-1)
	hot := int32(int(sh)*s.p.Accts + s.r.n(s.p.Accts/100+1))
	switch s.p.Attack {
	case "migrate":
		switch s.r.n(4) {
		case 0:
			for i := len(s.txs) - 1; i >= 0 && i > len(s.txs)-4000; i-- {
				if x := &s.txs[i]; !x.mig && int32(x.src) == sh && x.resv == 1 && s.r.f() < 0.5 {
					pick = x.a
					break
				}
			}
		case 1, 2:
			for i := len(b.ops) - 1; i >= 0; i-- {
				o := b.ops[i]
				if o.k == opVoteSrc {
					pick = s.txs[o.tx].a
					break
				}
				if o.k == opVoteDst {
					pick = s.txs[o.tx].b
					break
				}
			}
		case 3:
			pick = hot
		}
	case "storm-migrate", "storm-all":
		pick = hot
	case "havoc":
		if s.r.f() < 0.3 {
			pick = hot
		}
	}
	if pick >= 0 {
		want = append(append([]int32(nil), want...), s.newMig(sh, pick))
	}
	return want
}

func (s *Sim) control(m Msg) {
	if m.d == 6 {
		s.mu += math.Log(s.p.Slow)
		return
	}
	if m.d == 5 {
		for i := int32(0); i < s.nb; i++ {
			s.vals[i].byz = true
		}
		return
	}
	if s.now > s.p.Dur {
		return
	}
	direct := func(sh int, p uint8) {
		s.nowN[sh]++
		s.sw[[2]int32{int32(sh), s.nowN[sh]}] = &swRec{t0: s.now}
		s.res.Switches++
		for _, id := range s.mem[sh] {
			s.at(s.now+s.delay(), Msg{kind: mSwitch, to: id, d: p, shardT: int32(sh)})
		}
	}
	switch m.d {
	case 8:
		s.resent(m.tx)
	case 7:
		s.place()
		s.at(s.now+s.p.Every, m)
	case 4:
		s.learn(m.sh, direct)
		s.at(s.now+agentEvery, m)
	case 0:
		if !s.p.Rules.R2 {
			direct(s.r.n(s.p.K), uint8(s.r.n(2)))
		} else {
			s.res.Rejected++
		}
		s.at(s.now+1+2*s.r.f(), m)
	case 1:
		sh := m.sh
		s.tgt[sh] = pPBFT + pJolt - s.tgt[sh]
		s.res.SwAsked++
		if s.now <= s.p.Dur-30 {
			s.res.SwDue++
		}
		if s.p.Ckpt > 0 {
			q := s.cmdq[sh][:0]
			for _, c := range s.cmdq[sh] {
				if c.k != kSwitch {
					q = append(q, c)
				}
			}
			s.cmdq[sh] = q
		}
		if !s.p.Rules.R2 {
			direct(int(sh), uint8(s.tgt[sh]))
		} else {
			s.cmdID++
			s.cmdq[sh] = append(s.cmdq[sh], Cmd{k: kSwitch, p: s.tgt[sh], id: s.cmdID, t0: s.now})
		}
		s.at(s.now+s.p.SwEvery, m)
	case 2:
		s.res.MigAsked++
		a := int32(s.rk.n(s.p.Accts/100 + 1))
		if s.p.Streams {
			d, gap := s.rk.n(s.p.K-1), s.rk.exp()
			if h := s.home[a]; h >= 0 {
				s.migq[h] = append(s.migq[h], s.newMigTo(int32(h), a, d))
			}
			s.at(s.now+gap/s.p.MigRate, m)
			return
		}
		if h := s.home[a]; h >= 0 {
			s.migq[h] = append(s.migq[h], s.newMig(int32(h), a))
		}
		s.at(s.now+s.r.exp()/s.p.MigRate, m)
	case 3:
		s.cmdID++
		s.cmdq[0] = append(s.cmdq[0], Cmd{k: kRedraw, id: s.cmdID, t0: s.now})
		if int(m.v) < s.p.Redraws {
			m.v++
			s.at(s.now+45, m)
		}
	}
}

func (s *Sim) applyCmd(t float64, sh, h int32, c Cmd) {
	s.drop(sh, c.id)
	switch c.k {
	case kSwitch:
		if c.fb {
			s.res.Falls++
		} else {
			s.res.Switches++
		}
		if s.p.SwEpoch {
			s.next[sh] = c
			return
		}
		s.instNo[sh]++
		s.proto[sh] = uint8(c.p)
		s.h0[sh][s.instNo[sh]] = h + 1
		s.sw[[2]int32{sh, int32(s.instNo[sh])}] = &swRec{t0: c.t0, fb: c.fb}
	case kMove:
		s.move(t, sh, c.a)
	case kRedraw, kSched:
		s.bpend, s.sched, s.tBound, s.nclosed = true, c.k == kSched, t, 0
		s.pend[0] = true
		s.unlock(t, 0)
		for z := 1; z < s.p.K; z++ {
			s.at(t+s.certDelay(2*((s.p.N-1)/3)+1, (1-s.p.F)*(1-s.p.F)), Msg{kind: mOp, sh: int32(z), d: opBoundary, v: s.epoch & 127})
		}
	case kClose:
		s.closeAt[sh] = t
		dl := s.certDelay(2*((s.p.N-1)/3)+1, (1-s.p.F)*(1-s.p.F))
		if sh != 0 {
			s.at(t+dl, Msg{kind: mOp, sh: 0, d: opClosed, v: s.epoch & 127, tx: sh})
		} else {
			s.at(t+dl, Msg{kind: mDraw})
		}
	}
}

func (s *Sim) draw(t float64) {
	old := make([]int32, len(s.vals))
	for i := range s.vals {
		old[i] = s.vals[i].sh
	}
	for _, o := range s.open {
		if o != 0 {
			s.res.OpenAtDraw++
		}
	}
	if s.p.Streams {
		for sh := 0; sh < s.p.K; sh++ {
			for i := len(s.canon[sh]) - 1; i > 0; i-- {
				b := &s.blocks[s.canon[sh][i]]
				if b.nfin >= int32((s.p.N-1)/3+1) {
					break
				}
				b.nfin = 1 << 20
				s.confirm(t, int32(sh), b)
			}
		}
	}
	s.assign(s.p.K * s.p.N)
	s.epoch++
	if s.sched {
		s.early = 0
	} else {
		s.early++
	}
	s.bpend = false
	for sh := 0; sh < s.p.K; sh++ {
		s.pend[sh], s.newEp[sh], s.failR[sh] = false, true, 0
		s.instNo[sh]++
		s.h0[sh][s.instNo[sh]] = int32(len(s.canon[sh]))
		if c := s.next[sh]; c.k == kSwitch {
			s.proto[sh] = uint8(c.p)
			s.sw[[2]int32{int32(sh), int32(s.instNo[sh])}] = &swRec{t0: c.t0, fb: c.fb}
			s.next[sh] = Cmd{}
		}
	}
	for i := range s.vals {
		v := &s.vals[i]
		c := s.canon[v.sh]
		v.wait, v.back, v.tal, v.vcs = true, nil, nil, nil
		v.inst, v.proto, v.h, v.last = s.instNo[v.sh], s.proto[v.sh], int32(len(c)), c[len(c)-1]
		at := t + s.delay()
		if v.sh != old[i] && !v.byz {
			at += s.delay() + s.p.StateMB*1e6/bw
			s.res.Bytes += s.p.StateMB * 1e6
		}
		s.at(at, Msg{kind: mEpoch, to: v.id, inst: v.inst, shardT: v.sh})
	}
}

func (s *Sim) move(t float64, sh, a int32) {
	if sh == 0 || s.vals[a].sh != sh {
		return
	}
	for i, o := range s.mem[0] {
		if s.vals[o].byz {
			continue
		}
		ia := s.idx[a]
		s.mem[0][i], s.mem[sh][ia] = a, o
		s.idx[a], s.idx[o] = int32(i), ia
		for _, z := range []struct{ id, sh int32 }{{a, 0}, {o, sh}} {
			v, c := &s.vals[z.id], s.canon[z.sh]
			v.sh, v.h, v.last = z.sh, int32(len(c)), c[len(c)-1]
			v.inst, v.proto, v.tal, v.back = s.instNo[z.sh], s.proto[z.sh], nil, nil
			s.enter(t, v)
		}
		break
	}
	n := 0
	for _, id := range s.mem[0] {
		if s.vals[id].byz {
			n++
		}
	}
	if n > s.res.MaxByz {
		s.res.MaxByz = n
	}
}

func (s *Sim) execMig(t float64, sh int32, o Op, x *Tx) bool {
	a := x.a
	switch o.k {
	case opDrain:
		if s.free(a, sh) && x.vS == dNone && !s.pend[sh] {
			s.drain[a], x.tLock = o.tx, t

			s.dropMig(sh, o.tx)
			s.migq[sh] = append(s.migq[sh], o.tx)
		}
	case opMig:
		s.dropMig(sh, o.tx)
		if x.vS != dNone {
			return true
		}
		if !s.p.Rules.R5 {
			x.vS, x.apS, x.apD = dCommit, dCommit, dCommit
			if int32(s.home[a]) == sh {
				s.home[a], s.route[a] = x.dst, x.dst
				s.res.MigOK++
			}
			return true
		}
		if s.drain[a] == o.tx {
			s.drain[a] = -1
		} else {
			x.tLock = t
		}
		full := !s.p.Rules.R5Pre && !s.p.Rules.R5NoFreeze && !s.p.Rules.R5NoRef
		if full && (!s.free(a, sh) || s.held[a] != 0 || s.refs[a] != 0 || s.pend[sh]) {
			s.res.Miss++
		}
		if !s.free(a, sh) || s.pend[sh] {
			x.vS, x.apS, x.apD = dAbort, dAbort, dAbort
			return true
		}
		x.vS, x.epoch = dCommit, s.epoch
		if !s.p.Rules.R5NoFreeze {
			s.frozen[a] = o.tx
		}
		s.open[sh]++
		s.voted(t, o.tx, sh)
		s.at(t+s.certDelay(2*((s.p.N-1)/3)+1, (1-s.p.F)*(1-s.p.F)), Msg{kind: mOp, sh: int32(x.dst), d: opVoteDst, tx: o.tx})
	case opVoteDst:
		if x.vD != dNone || x.epoch < s.epoch || x.apD != dNone {
			return true
		}
		x.vD = dAbort
		if !s.pend[sh] {
			x.vD = dCommit
			s.open[sh]++
		}
		s.voted(t, o.tx, sh)
	case opApply:
		if int32(x.src) == sh {
			if x.apS != dNone {
				return true
			}
			x.apS = o.d
			s.open[sh]--
			if o.d == dAbort {
				s.res.MigAb++
				s.thaw(t, x)
				return true
			}
			if int32(s.home[a]) != sh {
				s.violate(&s.res.S3Neg)
				return true
			}
			s.home[a] = -1
			s.at(t+s.certDelay(2*((s.p.N-1)/3)+1, (1-s.p.F)*(1-s.p.F)), Msg{kind: mOp, sh: int32(x.dst), d: opInstall, tx: o.tx})
		} else if o.d == dAbort && x.apD == dNone {
			x.apD = dAbort
			if x.vD == dCommit {
				s.open[sh]--
			}
		}
	case opInstall:
		if x.apD != dNone {
			return true
		}
		x.apD = dCommit
		s.open[sh]--
		s.home[a], s.route[a] = x.dst, x.dst
		s.res.MigOK++
		s.thaw(t, x)
	}
	return true
}

func (s *Sim) unlock(t float64, sh int32) {
	for a, id := range s.drain {
		if id >= 0 && int32(s.home[a]) == sh {
			s.drain[a] = -1
			s.res.Unavail = append(s.res.Unavail, t-s.txs[id].tLock)
			s.res.MigRef++
			s.dropMig(sh, id)
		}
	}
}

func (s *Sim) thaw(t float64, x *Tx) {
	s.frozen[x.a] = -1
	s.res.Unavail = append(s.res.Unavail, t-x.tLock)
}
