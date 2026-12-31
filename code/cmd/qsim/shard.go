package main

import "math"

func (s *Sim) enter(t float64, v *Val) {
	v.v, v.prop, v.lockV, v.lockB, v.prep, v.com = 1, -1, 0, -1, false, false
	v.vcs = v.vcs[:0]
	v.proposedV = 0
	if v.proto == pJolt {
		v.rnd, v.votedR, v.hiQ, v.hiR, v.tcR, v.tcHi, v.fails, v.rfin, v.seenR, v.toR, v.tcMR = 1, 0, v.last, 0, 0, 0, 0, 0, 0, -1, -1
		s.jtimer(t, v)
		s.jlead(t, v)
		return
	}
	s.timer(t, v)
	if s.leader(v.sh, v.h, v.inst, 1) == v.id {
		s.at(t+s.wait(v), Msg{kind: mTick, to: v.id, h: v.h, inst: v.inst, v: 1, shardT: v.sh})
	}
}
func (s *Sim) timer(t float64, v *Val) {
	if v.byz {
		return
	}
	e := float64(v.v - 1)
	if s.p.VPer > 0 {
		e = float64((int(v.v) - 1) / s.p.VPer)
	}
	s.at(t+s.first(v)*math.Pow(2, e), Msg{kind: mTimer, to: v.id, h: v.h, inst: v.inst, v: v.v, shardT: v.sh})
}

func (s *Sim) joined(t float64, v *Val, inst int32) {
	if v.byz {
		return
	}
	if r := s.sw[[2]int32{v.sh, inst}]; r != nil {
		r.n++
		if r.n == s.quorum(pPBFT, s.p.N) && r.fb {
			s.res.FallAt = append(s.res.FallAt, t)
		} else if r.n == s.quorum(pPBFT, s.p.N) {
			s.res.SwDelay = append(s.res.SwDelay, t-r.t0)
			if r.t0 <= s.p.Dur-30 && t-r.t0 <= 30 {
				s.res.SwIn30++
			}
		}
	}
}

func (s *Sim) replay(t float64, v *Val) {
	old := v.back
	v.back = nil
	for _, m := range old {
		s.shardMsg(t, v, m)
	}
	if v.proto != pJolt && !v.wait {
		s.progress(t, v)
	}
}

func (s *Sim) build(sh, h int32, inst int16, round, parent int32, byz bool) int32 {
	b := Block{h: h, inst: inst, round: round, parent: parent, m: s.bm}
	id := int32(len(s.blocks))
	if parent >= 0 {
		if p := &s.blocks[parent]; p.inst == inst && (p.stop || p.after) {
			b.after = true
			s.blocks = append(s.blocks, b)
			return id
		}
	}

	anc := map[Op]bool{}
	bnd := false
	cmds := map[int32]bool{}
	fails := s.evidence(&b)
	if int(sh) < s.p.K {
		fails += s.failR[sh]
	}
	for p := parent; p >= 0 && s.blocks[p].h >= int32(len(s.canon[sh])); p = s.blocks[p].parent {
		q := &s.blocks[p]
		bnd = bnd || q.cmd.k == kRedraw || q.cmd.k == kSched
		cmds[q.cmd.id] = true
		fails += s.evidence(q)
		for _, o := range q.ops {
			anc[o] = true
		}
	}
	most := s.limit(&b)
	take := func(q []Op) {
		for _, o := range q {
			if len(b.ops) >= most {
				return
			}
			if (o.k == opVoteSrc || o.k == opVoteDst) && s.txs[o.tx].epoch > s.epoch {
				continue
			}
			if !anc[o] {
				b.ops = append(b.ops, o)
			}
		}
	}
	take(s.fast[sh])
	take(s.slow[sh])
	if int(sh) < s.p.K {
		hold := s.onHold(sh, fails)
		switch {
		case s.pend[sh] && s.open[sh] == 0 && (sh != 0 || s.nclosed == s.p.K-1):
			b.cmd, b.stop = Cmd{k: kClose}, true
		case sh == 0 && s.p.EpochH > 0 && h%int32(s.p.EpochH) == 0 && !s.bpend && !bnd && s.now < s.p.Dur:
			b.cmd = Cmd{k: kSched}
		case s.mustFall(sh, h, inst, hold):
			b.cmd, b.stop = Cmd{k: kSwitch, p: pPBFT, t0: s.now, fb: true}, !s.p.SwEpoch
			if byz {
				b.cmd, b.stop, b.bad = Cmd{}, false, true
			}
		default:
			if c, ok := s.command(sh, h, cmds); ok {
				if s.admissible(sh, h, c, bnd) && !(c.k == kSwitch && s.p.Guard > 0 && (hold && c.p != pPBFT || !s.p.SwEpoch && c.p == int(s.proto[sh]))) {
					b.cmd = c
				} else if byz {
					b.cmd, b.bad = c, true
				} else {
					s.res.Rejected++
					s.drop(sh, c.id)
				}
			}
			b.stop = b.cmd.k == kSwitch && !s.p.SwEpoch
		}
		s.migrations(sh, &b, anc, bnd, byz)
	}
	s.blocks = append(s.blocks, b)
	return id
}

func (s *Sim) admissible(sh, h int32, c Cmd, bnd bool) bool {
	switch c.k {
	case kSwitch:
		return (!s.p.Rules.R1 || c.p == pPBFT || c.p == pJolt) && s.ckpt(h)
	case kMove:
		return !s.p.Rules.R3
	case kRedraw:
		if sh != 0 || s.bpend || bnd {
			return false
		}
		return !s.p.Rules.R4 || s.early < s.p.Rho
	}
	return true
}

func (s *Sim) migrations(sh int32, b *Block, anc map[Op]bool, pend, byz bool) {
	want := s.migTargets(sh, b, anc)
	if len(want) == 0 {
		return
	}
	src, dst, lock := map[int32]bool{}, map[int32]bool{}, map[int32]bool{}
	see := func(o Op) {
		if o.k == opBoundary {
			pend = true
		}
		if o.k == opBoundary || o.k == opClosed {
			return
		}
		x := &s.txs[o.tx]
		switch o.k {
		case opVoteSrc, opMig:
			src[x.a] = true
		case opVoteDst:
			dst[x.b] = true
		case opDrain:
			lock[x.a] = true
		}
	}
	for _, o := range b.ops {
		see(o)
	}
	for o := range anc {
		see(o)
	}
	for _, id := range want {
		o := Op{opMig, 0, id}
		if anc[o] {
			continue
		}
		a := s.txs[id].a
		r := s.p.Rules
		ok := int32(s.home[a]) == sh && (s.drain[a] < 0 || s.drain[a] == id) && (!lock[a] || s.drain[a] == id)
		if r.R5 {
			ok = ok && s.frozen[a] < 0 && s.held[a] == 0 && !s.pend[sh] && (r.R5Pre || !pend)
			if !r.R5NoRef {
				ok = ok && s.refs[a] == 0
			}
			if !r.R5Pre && (r.LockStrict || s.drain[a] != id) {
				ok = ok && !src[a] && (r.R5NoRef || !dst[a])
			}
		}
		if !ok && r.Drain && int32(s.home[a]) == sh && s.frozen[a] < 0 && !s.pend[sh] && !pend {
			if s.drain[a] == id {
				continue
			}
			if d := (Op{opDrain, 0, id}); s.drain[a] < 0 && !lock[a] {
				lock[a] = true
				b.ops = append(b.ops, d)
				continue
			} else if anc[d] {
				continue
			}
		}
		if !ok && !byz {
			s.res.MigRef++
			s.dropMig(sh, id)
			continue
		}
		b.bad = b.bad || !ok
		src[a] = true
		b.ops = append(b.ops, o)
	}
}

func (s *Sim) bcast(t float64, v *Val, m Msg, bytes float64) {
	m.from, m.shardT = v.id, v.sh
	for _, id := range s.mem[v.sh] {
		m.to = id
		s.send(t, m, bytes)
	}
}

func (s *Sim) split(t float64, v *Val, m Msg, a, b int32, size float64) {
	m.from, m.shardT = v.id, v.sh
	hon := 0
	for _, id := range s.mem[v.sh] {
		m.to, m.blk = id, a
		if !s.vals[id].byz {
			hon++
			if hon%2 == 1 {
				m.blk = b
			}
		} else {
			s.send(t, m, size)
			m.blk = b
		}
		s.send(t, m, size)
	}
}

func (s *Sim) propose(t float64, v *Val, view int16) {
	key := int32(v.inst)<<16 | int32(view)
	if v.proposedV == key {
		return
	}
	v.proposedV = key
	must := int32(-1)
	hv := int16(0)
	for i := range v.vcs {
		if v.vcs[i].v == view && v.vcs[i].lockV > hv {
			hv, must = v.vcs[i].lockV, v.vcs[i].lockB
		}
	}
	if v.byz && s.p.ByzMode == "silent" {
		return
	}
	a := must
	if a < 0 {
		s.bm = s.parentDelay(v, v.last)
		a = s.build(v.sh, v.h, v.inst, -int32(view), v.last, v.byz)
	}
	size := 200 + 200*float64(len(s.blocks[a].ops))
	m := Msg{kind: mPropose, h: v.h, inst: v.inst, v: view, blk: a, lockB: must}
	if v.byz && must < 0 && s.p.ByzMode != "late" && !(s.p.ByzMode == "push" && s.blocks[a].bad) {
		s.split(t, v, m, a, s.build(v.sh, v.h, v.inst, -int32(view), v.last, true), size)
		return
	}
	s.bcast(t, v, m, size)
}

func (v *Val) add(k uint8, h int32, inst, vw int16, blk int32) int32 {
	for i := range v.tal {
		x := &v.tal[i]
		if x.kind == k && x.h == h && x.inst == inst && x.v == vw && x.blk == blk {
			x.n++
			return x.n
		}
	}
	v.tal = append(v.tal, Tally{k, inst, vw, h, blk, 1})
	return 1
}
func (v *Val) get(k uint8, h int32, inst, vw int16, blk int32) int32 {
	for i := range v.tal {
		x := &v.tal[i]
		if x.kind == k && x.h == h && x.inst == inst && x.v == vw && x.blk == blk {
			return x.n
		}
	}
	return 0
}

func (s *Sim) vote(t float64, v *Val, kind uint8, vw int16, blk int32) {
	s.bcast(t, v, Msg{kind: kind, h: v.h, inst: v.inst, v: vw, blk: blk, rep: s.reported(v)}, 150)
}

func (s *Sim) progress(t float64, v *Val) {
	if v.byz || v.wait {
		return
	}
	q := s.quorum(v.proto, s.p.N)
	if !v.com && v.prop >= 0 && v.get(mPrepare, v.h, v.inst, v.v, v.prop) >= q {
		v.com, v.lockV, v.lockB = true, v.v, v.prop
		s.vote(t, v, mCommit, v.v, v.prop)
	}
	for i := range v.tal {
		x := v.tal[i]
		if x.kind == mCommit && x.h == v.h && x.inst == v.inst && x.n >= q {
			if v.com && v.prop == x.blk {
				s.sample(v, (t-v.seen)/2)
			}
			s.finalizeTo(t, v, x.blk)
			return
		}
	}
}

func (s *Sim) finalizeTo(t float64, v *Val, blk int32) {
	if v.byz || v.wait {
		return
	}
	var chain []int32
	for p := blk; p >= 0 && s.blocks[p].h >= v.h; p = s.blocks[p].parent {
		if !s.blocks[p].after {
			chain = append(chain, p)
		}
	}
	if len(chain) == 0 || s.blocks[chain[len(chain)-1]].h != v.h {
		return
	}
	sh, fresh := v.sh, false
	for i := len(chain) - 1; i >= 0; i-- {
		if s.finalize(t, v, chain[i]) {
			fresh = true
		}
		if s.stop || v.sh != sh || v.wait {
			return
		}
	}
	if fresh || v.proto != pJolt {
		s.enter(t, v)
		s.replay(t, v)
	}
}

func (s *Sim) finalize(t float64, v *Val, blk int32) bool {
	sh, h := v.sh, v.h
	if int32(len(s.canon[sh])) == h {
		s.canon[sh] = append(s.canon[sh], blk)
		if int(sh) < s.p.K {
			if s.lastFin[sh] >= 10 && t < s.p.Dur {
				s.res.Gap = append(s.res.Gap, t-s.lastFin[sh])
			}
			s.lastFin[sh] = t
			if s.newEp[sh] {
				s.newEp[sh] = false
				s.res.Pause = append(s.res.Pause, t-s.tBound)
				s.res.Outage = append(s.res.Outage, t-s.closeAt[sh])
			}
		}
		s.execute(t, sh, blk)
		s.follow(t, sh, blk, v.inst)
	} else if s.canon[sh][h] != blk {
		s.violate(&s.res.S1)
		s.stop = true
		return false
	}
	b := &s.blocks[blk]
	b.nfin++
	if b.nfin == int32((s.p.N-1)/3+1) {
		s.confirm(t, sh, b)
	}
	if v.sh != sh {
		return false
	}
	v.h++
	v.last = blk
	if b.stop {
		s.bcast(t, v, Msg{kind: mFinal, h: b.h, inst: b.inst, blk: blk}, s.certSize())
		if b.cmd.k == kClose {
			v.wait = true
			return false
		}
		v.inst++
		v.proto = uint8(b.cmd.p)
		s.joined(t, v, int32(v.inst))
	}
	k := 0
	for _, x := range v.tal {
		if x.inst >= v.inst && (x.h >= v.h || (x.kind == jVote && int32(x.v)+2 >= v.rnd)) {
			v.tal[k] = x
			k++
		}
	}
	v.tal = v.tal[:k]
	return b.stop
}

func (s *Sim) follow(t float64, sh, blk int32, inst int16) {
	b := s.blocks[blk]
	for _, id := range s.mem[sh] {
		w := &s.vals[id]
		if !w.byz {
			continue
		}
		w.h, w.last, w.inst = b.h+1, blk, inst
		if b.stop {
			if b.cmd.k == kClose {
				w.wait = true
				continue
			}
			w.inst, w.proto = inst+1, uint8(b.cmd.p)
		}
		if b.stop || w.proto != pJolt {
			s.enter(t+s.delay(), w)
		}
	}
}

func (s *Sim) shardMsg(t float64, v *Val, m Msg) {
	if m.shardT != v.sh {
		return
	}
	if v.byz {
		s.byzShard(t, v, m)
		return
	}
	if m.kind == mFinal {
		if !v.wait && s.blocks[m.blk].h >= v.h && m.inst >= v.inst {
			s.finalizeTo(t, v, m.blk)
		}
		return
	}
	if v.last >= 0 && m.h < v.h && m.from != v.id && (m.kind == mVC || (m.kind == jTO && (m.inst < v.inst || m.lockV == 0))) {

		s.send(t, Msg{kind: mFinal, from: v.id, to: m.from, h: v.h - 1, inst: s.blocks[v.last].inst, blk: v.last, shardT: v.sh}, s.certSize())
		if m.kind == mVC {
			return
		}
	}
	if m.inst < v.inst {
		return
	}
	if v.wait || m.inst > v.inst {
		if len(v.back) < 8192 {
			v.back = append(v.back, m)
		}
		return
	}
	if v.proto == pJolt {
		if m.kind >= jProp && m.kind <= jSync {
			s.jolt(t, v, m)
		}
		return
	}
	if m.h < v.h {
		return
	}
	switch m.kind {
	case mPrepare, mCommit:
		v.add(m.kind, m.h, m.inst, m.v, m.blk)
		if m.kind == mCommit {
			s.report(v, m)
		}
		if m.h == v.h {
			s.progress(t, v)
		}
		return
	}
	if m.h > v.h {
		if len(v.back) < 8192 {
			v.back = append(v.back, m)
		}
		return
	}
	switch m.kind {
	case mPropose:
		if m.v < v.v || m.from != s.leader(v.sh, v.h, v.inst, m.v) || s.blocks[m.blk].parent != v.last {
			return
		}
		if m.v > v.v {
			v.v, v.prop, v.prep, v.com = m.v, -1, false, false
			s.timer(t, v)
		}
		if v.prep {
			return
		}
		if m.lockB < 0 && s.blocks[m.blk].bad && !s.p.Rules.FilterOnly {
			s.res.Rejected++
			return
		}
		v.prop, v.prep, v.seen = m.blk, true, t
		s.vote(t, v, mPrepare, v.v, m.blk)
		s.progress(t, v)
	case mVC:
		if m.v < v.v && s.leader(v.sh, v.h, v.inst, m.v) != v.id {
			return
		}
		if s.collect(v, m) == s.quorum(v.proto, s.p.N) {
			s.propose(t, v, m.v)
		}
	}
}

func (s *Sim) collect(v *Val, m Msg) int32 {
	n := int32(1)
	for i := range v.vcs {
		if v.vcs[i].v == m.v {
			if v.vcs[i].from == m.from {
				return -1
			}
			n++
		}
	}
	v.vcs = append(v.vcs, m)
	return n
}

func (s *Sim) byzShard(t float64, v *Val, m Msg) {
	if s.p.ByzMode == "silent" || v.wait {
		return
	}
	if m.kind >= jProp && m.kind <= jSync {
		if v.proto == pJolt && m.inst == v.inst {
			s.jolt(t, v, m)
		}
		return
	}
	switch m.kind {
	case mPropose:
		h, in := v.h, v.inst
		v.h, v.inst = m.h, m.inst
		s.vote(t, v, mPrepare, m.v, m.blk)
		s.vote(t, v, mCommit, m.v, m.blk)
		v.h, v.inst = h, in
	case mVC:
		if m.h == v.h && m.inst == v.inst && s.collect(v, m) >= s.quorum(v.proto, s.p.N)-int32(s.res.MaxByz) {
			s.propose(t, v, m.v)
		}
	}
}

func (s *Sim) jtimer(t float64, v *Val) {
	if !v.byz {
		e := math.Min(float64(v.fails), 6)
		if s.p.Rota {
			e = float64((v.rnd - v.rfin) / int32(s.p.N))
		}
		s.at(t+s.first(v)*math.Pow(2, e), Msg{kind: jTimer, to: v.id, inst: v.inst, v: int16(v.rnd), shardT: v.sh})
	}
}

func (s *Sim) jlead(t float64, v *Val) {
	if s.jleader(v.sh, v.inst, v.rnd) == v.id {
		s.at(t+s.wait(v), Msg{kind: mTick, to: v.id, inst: v.inst, v: int16(v.rnd), shardT: v.sh})
	}
}

func (s *Sim) roundIn(blk int32, inst int16) int32 {
	if blk < 0 || s.blocks[blk].inst != inst {
		return 0
	}
	return s.blocks[blk].round
}

func (s *Sim) learnQC(t float64, v *Val, c int32) {
	b := s.blocks[c]
	if b.round > v.hiR {
		v.hiR, v.hiQ = b.round, c
	}
	if b.round+1 > v.rnd {
		v.rnd, v.fails = b.round+1, 0
		s.jtimer(t, v)
		s.jlead(t, v)
	}
	if p := b.parent; s.roundIn(p, b.inst) > 0 && s.blocks[p].round+1 == b.round {
		if r := s.blocks[p].round; r > v.rfin {
			v.rfin = r
		}
		s.finalizeTo(t, v, p)
	}
}

func (s *Sim) jpropose(t float64, v *Val) {
	r := v.rnd
	if v.proposedV == r {
		return
	}
	v.proposedV = r
	if v.byz && s.p.ByzMode == "silent" {
		return
	}
	d := uint8(0)
	if v.hiR != r-1 {
		if v.tcR != r-1 {
			return
		}
		d = 1
	}
	h := v.h
	if v.hiQ >= 0 {
		h = s.blocks[v.hiQ].h + 1
	}
	s.bm = s.parentDelay(v, v.hiQ)
	a := s.build(v.sh, h, v.inst, r, v.hiQ, v.byz)
	size := 200 + 200*float64(len(s.blocks[a].ops)) + 64*43*float64(1+d)
	m := Msg{kind: jProp, h: h, inst: v.inst, v: int16(r), blk: a, d: d, lockV: int16(v.tcHi)}
	if v.byz && s.p.ByzMode != "late" && !(s.p.ByzMode == "push" && s.blocks[a].bad) {
		s.split(t, v, m, a, s.build(v.sh, h, v.inst, r, v.hiQ, true), size)
		return
	}
	s.bcast(t, v, m, size)
}

func (s *Sim) jolt(t float64, v *Val, m Msg) {
	inst, r := v.inst, int32(m.v)
	left := func() bool { return s.stop || v.inst != inst || v.wait }
	switch m.kind {
	case jProp:
		b := s.blocks[m.blk]
		pr := s.roundIn(b.parent, inst)
		if pr > 0 {
			s.learnQC(t, v, b.parent)
			if left() {
				return
			}
		}
		if m.d == 1 && r > v.rnd {
			v.rnd, v.tcR, v.tcHi = r, r-1, int32(m.lockV)
			s.jtimer(t, v)
		}
		if m.from != s.jleader(v.sh, inst, r) {
			return
		}
		if !v.byz {
			if r != v.rnd || r <= v.votedR || (pr != r-1 && (m.d == 0 || pr < int32(m.lockV))) || (pr == 0 && b.parent != v.last) {
				return
			}
			if b.bad && !s.p.Rules.FilterOnly {
				s.res.Rejected++
				return
			}
			v.votedR = r
			if pr == r-1 && v.seenR == pr && pr > 0 {
				s.sample(v, (t-v.seen-pause)/2)
			}
			v.seen, v.seenR = t, r
		}
		s.send(t, Msg{kind: jVote, from: v.id, to: s.jleader(v.sh, inst, r+1), inst: inst, v: m.v, blk: m.blk, shardT: v.sh, rep: s.reported(v)}, 150)
	case jVote:
		s.report(v, m)
		if v.add(jVote, 0, inst, m.v, m.blk) == s.quorum(v.proto, s.p.N) {
			s.learnQC(t, v, m.blk)
		}
	case jTO:
		if s.roundIn(m.lockB, inst) > 0 {
			s.learnQC(t, v, m.lockB)
			if left() {
				return
			}
		}
		if r < v.rnd {
			if m.from != v.id && !v.byz {
				d := uint8(0)
				if v.tcR == v.rnd-1 {
					d = 1
				}
				s.send(t, Msg{kind: jSync, d: d, from: v.id, to: m.from, inst: inst, v: int16(v.rnd), lockV: int16(v.tcHi), lockB: v.hiQ, shardT: v.sh}, 200+64*86)
			}
			return
		}
		if s.collect(v, m) == s.quorum(v.proto, s.p.N) {
			hi := int32(0)
			for i := range v.vcs {
				if v.vcs[i].v == m.v && int32(v.vcs[i].lockV) > hi {
					hi = int32(v.vcs[i].lockV)
				}
			}
			s.timeouts(t, v, r)
			s.byTC(t, v, r+1, hi)
		}
	case jSync:
		if s.roundIn(m.lockB, inst) > 0 {
			s.learnQC(t, v, m.lockB)
			if left() {
				return
			}
		}
		if m.d == 1 && r > v.rnd {
			s.byTC(t, v, r, int32(m.lockV))
		}
	}
}

func (s *Sim) byTC(t float64, v *Val, r, hi int32) {
	v.rnd, v.tcR, v.tcHi = r, r-1, hi
	k := 0
	for _, m := range v.vcs {
		if int32(m.v) >= r {
			v.vcs[k] = m
			k++
		}
	}
	v.vcs = v.vcs[:k]
	s.jtimer(t, v)
	s.jlead(t, v)
}

func (s *Sim) cost(m *Msg) float64 {
	q := math.Floor(2*float64(s.p.N)/3 + 1)
	c := s.tc
	switch m.kind {
	case mPropose, jProp:
		c += s.tv * float64(len(s.blocks[m.blk].ops))
		if s.p.Rules.R1 && s.p.Rules.R2 && s.p.Rules.R5 {
			c += s.sv * float64(len(s.blocks[m.blk].ops))
		}
		c += s.tv
		if m.kind == jProp {
			c += s.tv * q * float64(1+m.d)
		} else if m.v > 1 {
			c += s.tv * q
		}
	case mPrepare, mCommit, mVC, jVote, jTO, xPrepare, xCommit, xVC:
		c += s.tv
	case mFinal, jSync, xVote, xStart:
		c += s.tv * q
	case xPropose:
		c += s.tv * 2 * q
	case xPC, xDC:
		c += s.tv * math.Floor(4*float64(s.p.N)/3+1)
	case mTimer, mTick, jTimer, xTimer, mSwitch, mEpoch:
		return 0
	}
	return c
}

func (s *Sim) Run() *Res {
	end := s.p.Dur + s.p.Drain
	for len(s.q) > 0 && !s.stop {
		e := s.q.pop()
		if e.t > end {
			break
		}
		s.now = e.t
		s.res.Events++
		m := e.m
		switch m.kind {
		case mArrive:
			s.arrive(m.sh)
			continue
		case mOp:
			s.queueOp(m.sh, Op{m.d, uint8(m.v), m.tx})
			continue
		case mCtl:
			s.control(m)
			continue
		case mDraw:
			s.draw(e.t)
			continue
		case xRelease, xRefTO:
			s.xGlobal(m)
			continue
		}
		v := &s.vals[m.to]
		t := e.t
		if v.busy > t {
			t = v.busy
		}
		c := s.cost(&m)
		t += c
		if !v.byz && e.t >= 10 && e.t <= s.p.Dur {
			s.res.Busy += c
			if (m.kind == mPropose || m.kind == jProp) && s.p.Rules.R1 && s.p.Rules.R2 && s.p.Rules.R5 {
				s.res.ShieldBusy += s.sv * float64(len(s.blocks[m.blk].ops))
			}
		}
		v.busy = t
		here := m.shardT == v.sh && m.inst == v.inst && !v.wait
		switch {
		case m.kind >= xVote:
			s.xMsg(t, v, m)
		case m.kind == mTimer:
			if here && m.h == v.h && m.v == v.v && !v.byz {
				s.res.VChg++
				v.v++
				v.prop, v.prep, v.com = -1, false, false
				s.timer(t, v)
				s.send(t, Msg{kind: mVC, from: v.id, to: s.leader(v.sh, v.h, v.inst, v.v), h: v.h, inst: v.inst, v: v.v, lockV: v.lockV, lockB: v.lockB, shardT: v.sh}, 200+64*43)
			}
		case m.kind == jTimer:
			if here && v.proto == pJolt && int32(m.v) == v.rnd {
				s.res.VChg++
				v.fails++
				if v.votedR < v.rnd {
					v.votedR = v.rnd
				}
				s.jtimer(t, v)
				if v.toR != v.rnd {
					v.toR, v.toAt = v.rnd, t
				}
				s.bcast(t, v, Msg{kind: jTO, rep: s.reported(v), h: v.h, inst: v.inst, v: m.v, lockV: int16(v.hiR), lockB: v.hiQ}, 200+64*43)
			}
		case m.kind == mTick:
			if !here {
				break
			}
			if v.proto == pJolt {
				if int32(m.v) == v.rnd {
					s.jpropose(t, v)
				}
			} else if m.h == v.h && m.v == v.v {
				s.propose(t, v, m.v)
			}
		case m.kind == mEpoch:
			if m.shardT == v.sh && m.inst == v.inst && v.wait {
				v.wait = false
				s.joined(t, v, int32(v.inst))
				s.enter(t, v)
				s.replay(t, v)
			}
		case m.kind == mSwitch:
			if m.shardT == v.sh && !v.wait {
				v.inst++
				v.proto = m.d
				v.tal = v.tal[:0]
				s.joined(t, v, int32(v.inst))
				s.enter(t, v)
				s.replay(t, v)
			}
		default:
			s.shardMsg(t, v, m)
		}
	}
	for i := range s.vals {
		if !s.vals[i].byz {
			s.res.HonestSec += s.p.Dur - 10
		}
	}
	s.finish()
	return &s.res
}
