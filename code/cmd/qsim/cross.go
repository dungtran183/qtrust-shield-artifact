package main

import "math"

func (s *Sim) arrive(sh int32) {
	if s.now > s.p.Dur {
		return
	}
	if s.tail != nil {
		s.arriveTrace()
		return
	}
	rate := s.p.Rate
	if sh == 0 {
		rate *= s.p.Hot
	}
	if s.p.Phase > 0 && int(s.now/s.p.Phase)%2 == 1 {
		rate *= s.p.RateHi / s.p.Rate
	}
	if s.ag != nil {
		s.ag[sh].arr++
	}
	s.at(s.now+s.ra.exp()/rate, Msg{kind: mArrive, sh: sh})
	z := func(sh int) int32 {
		n := s.p.Accts
		if s.ra.f() < 0.2 {
			n = n/100 + 1
		}
		return int32(sh*s.p.Accts + s.ra.n(n))
	}
	src := int(sh)
	if s.now >= 10 {
		s.res.Offered++
	}
	t := Tx{t0: s.now, a: z(src), amt: int64(1 + s.ra.n(20)), tLock: -1, epoch: s.epoch}
	if s.bpend {
		t.epoch++
	}
	d := src
	if s.ra.f() < s.p.Cross && s.p.K > 1 {
		d = s.ra.n(s.p.K - 1)
		if d >= src {
			d++
		}

		if s.p.Hot > 1 && src != 0 && s.ra.f() < 0.5 {
			d = 0
		}
	}
	t.b = z(d)
	s.admit(t)
}

func (s *Sim) arriveTrace() {
	s.at(s.now+s.ra.exp()/(s.p.Rate*float64(s.p.K)), Msg{kind: mArrive})
	if s.tnext == len(s.ttx) {
		panic("the window of the trace is too short")
	}
	x := s.ttx[s.tnext]
	s.tnext++
	if s.now >= 10 {
		s.res.Offered++
	}
	t := Tx{t0: s.now, a: x[0], b: x[1], amt: int64(1 + s.ra.n(20)), tLock: -1, epoch: s.epoch}
	if s.bpend {
		t.epoch++
	}
	s.admit(t)
}

func (s *Sim) resubmit(t float64, tx int32) {
	x := &s.txs[tx]
	if x.again || int(x.try) >= s.p.Retry {
		return
	}
	x.again = true
	s.at(t+float64(int(1)<<x.try), Msg{kind: mCtl, d: 8, tx: tx})
}

func (s *Sim) resent(tx int32) {
	x := &s.txs[tx]
	if x.t0 >= 10 {
		s.res.Again++
	}
	t := Tx{t0: x.t0, a: x.a, b: x.b, amt: x.amt, tLock: -1, epoch: s.epoch, try: x.try + 1}
	if s.bpend {
		t.epoch++
	}
	s.admit(t)
}

func (s *Sim) admit(t Tx) {
	t.src, t.dst = s.route[t.a], s.route[t.b]
	t.crossed = t.src != t.dst
	if t.crossed && s.now >= 10 && t.try == 0 {
		s.res.OffX++
	}
	if s.tail != nil && s.now >= 10 && t.try == 0 {
		if s.res.LoadShare == nil {
			s.res.LoadShare = make([]int, s.p.K)
		}
		s.res.LoadShare[t.src]++
		if t.crossed {
			s.res.LoadShare[t.dst]++
		}
		if s.hot[t.a] || s.hot[t.b] {
			s.res.HotOff++
			if t.crossed {
				s.res.HotX++
			}
		}
	}
	id := int32(len(s.txs))
	s.txs = append(s.txs, t)
	if !t.crossed {
		s.slow[t.src] = append(s.slow[t.src], Op{opLocal, 0, id})
		return
	}
	s.slow[t.src] = append(s.slow[t.src], Op{opVoteSrc, 0, id})
	s.slow[t.dst] = append(s.slow[t.dst], Op{opVoteDst, 0, id})
}

func (s *Sim) queueOp(sh int32, o Op) {
	if o.k == opApply {
		t := &s.txs[o.tx]
		if int32(t.src) == sh {
			if t.qS {
				return
			}
			t.qS = true
		} else {
			if t.qD {
				return
			}
			t.qD = true
		}
	}
	s.fast[sh] = append(s.fast[sh], o)
}

func (s *Sim) execute(t float64, sh, blk int32) {
	b := &s.blocks[blk]
	s.res.Blocks++
	s.count(sh, b)
	in := map[Op]bool{}
	for _, o := range b.ops {
		in[o] = true
	}
	rm := func(q []Op) []Op {
		k, left := 0, len(in)
		for i, o := range q {
			if left == 0 {
				k += copy(q[k:], q[i:])
				return q[:k]
			}
			if in[o] {
				left--
				delete(in, o)
				continue
			}
			q[k] = o
			k++
		}
		return q[:k]
	}
	s.fast[sh], s.slow[sh] = rm(s.fast[sh]), rm(s.slow[sh])
	for _, o := range b.ops {
		s.exec(t, sh, o)
	}
	if b.cmd.k != 0 && int(sh) < s.p.K {
		s.applyCmd(t, sh, b.h, b.cmd)
	}
}

func (s *Sim) exec(t float64, sh int32, o Op) {
	switch o.k {
	case opBoundary:
		s.pend[sh] = true
		s.unlock(t, sh)
		return
	case opClosed:
		s.nclosed++
		return
	}
	x := &s.txs[o.tx]
	if x.mig && s.execMig(t, sh, o, x) {
		return
	}
	switch o.k {
	case opLocal:
		if x.vS != dNone {
			return
		}
		if s.frozen[x.a] >= 0 || s.frozen[x.b] >= 0 || s.drain[x.a] >= 0 || s.drain[x.b] >= 0 {
			s.res.AbFrozen++
		}
		if s.free(x.a, sh) && s.free(x.b, sh) && s.bal[x.a]-s.held[x.a] >= x.amt {
			s.bal[x.a] -= x.amt
			s.bal[x.b] += x.amt
			x.vS = dCommit
		} else {
			x.vS = dAbort
			if x.t0 >= 10 {
				s.res.LocalNo++
			}
		}
	case opVoteSrc:
		if x.vS != dNone || s.stale(t, o.tx) {
			return
		}
		if s.p.Rules.LateGuard && x.apS != dNone {
			x.vS = dAbort
			return
		}
		x.vS = dAbort
		if s.frozen[x.a] >= 0 || s.drain[x.a] >= 0 {
			s.res.AbFrozen++
		}
		if !s.pend[sh] && s.free(x.a, sh) && s.bal[x.a]-s.held[x.a] >= x.amt {
			x.vS = dCommit
			x.resv = 1
			s.open[sh]++
			s.refs[x.a]++
			x.tLock = t
			s.held[x.a] += x.amt
			if !s.p.Rules.CertLock {
				s.at(t+s.p.XTimeout, Msg{kind: xRelease, tx: o.tx})
			}
		}
		s.voted(t, o.tx, sh)
	case opVoteDst:
		if x.vD != dNone || s.stale(t, o.tx) {
			return
		}
		x.vD = dAbort
		if s.p.Rules.LateGuard && x.apD != dNone {
			return
		}
		if s.frozen[x.b] >= 0 || s.drain[x.b] >= 0 {
			s.res.AbFrozen++
		}
		if !s.pend[sh] && s.free(x.b, sh) {
			x.vD = dCommit
			s.open[sh]++
			s.refs[x.b]++
		}
		s.voted(t, o.tx, sh)
	case opRelease:
		if x.resv == 1 {
			x.resv = 3
			s.held[x.a] -= x.amt
			s.res.Lock = append(s.res.Lock, t-x.tLock)
			if av := s.bal[x.a] - s.held[x.a]; av > 0 && s.p.Attack != "" {
				s.bal[x.a] -= av
				s.bal[x.b] += av
			}
		}
	case opApply:
		if int32(x.src) == sh {
			if x.apS != dNone {
				return
			}
			x.apS = o.d
			if x.vS == dCommit {
				s.open[sh]--
				s.refs[x.a]--
			}
			had := x.resv == 1
			if had {
				s.held[x.a] -= x.amt
				x.resv = 3
				s.res.Lock = append(s.res.Lock, t-x.tLock)
			}
			if o.d == dCommit {
				x.resv = 2
				if !had {
					s.res.Unbacked++
				}
				if int32(s.home[x.a]) != sh && !s.p.Ideal {
					s.violate(&s.res.S3Neg)
				} else {
					s.bal[x.a] -= x.amt
					if s.bal[x.a] < 0 {
						s.violate(&s.res.S3Neg)
					}
				}
			}
		} else {
			if x.apD != dNone {
				return
			}
			x.apD = o.d
			if x.vD == dCommit {
				s.open[sh]--
				s.refs[x.b]--
			}
			if o.d == dCommit {
				s.bal[x.b] += x.amt
				if int32(s.home[x.b]) != sh && !s.p.Ideal {
					s.violate(&s.res.S3Diff)
				}
			}
		}
		if x.apS != dNone && x.apD != dNone && x.apS != x.apD {
			s.violate(&s.res.S3Diff)
		}
	case opRefVote:
		if o.d <= 2 {
			x.refS = o.d
		} else {
			x.refD = o.d - 2
		}
		if x.refDone {
			return
		}
		if x.refS == dAbort || x.refD == dAbort {
			s.refDecide(t, o.tx, dAbort)
		} else if x.refS == dCommit && x.refD == dCommit {
			s.refDecide(t, o.tx, dCommit)
		} else {
			s.at(t+s.p.XTimeout, Msg{kind: xRefTO, tx: o.tx})
		}
	case opRefAbort:
		if !x.refDone {
			s.refDecide(t, o.tx, dAbort)
		}
	}
}

func (s *Sim) confirm(t float64, sh int32, b *Block) {
	for _, o := range b.ops {
		if o.k == opBoundary || o.k == opClosed || s.txs[o.tx].mig {
			continue
		}
		x := &s.txs[o.tx]
		if s.pol != nil && (o.k == opLocal && x.vS == dCommit || o.k == opApply && int32(x.src) == sh && x.apS == dCommit) {
			s.pol.see(x.a, x.b)
		}
		if o.k == opLocal && x.vS == dAbort || o.k == opApply && x.apS == dAbort && x.apD == dAbort {
			s.resubmit(t, o.tx)
		}
		if x.t0 < 10 || x.t0 > s.p.Dur {
			continue
		}
		switch o.k {
		case opLocal:
			if x.vS == dCommit {
				s.res.LocalOK++
				s.res.LatL = append(s.res.LatL, t-x.t0)
				if t-x.t0 <= 30 {
					s.res.LocalIn30++
				}
				if s.ag != nil {
					s.ag[sh].sum += t - x.t0
					s.ag[sh].n++
				}
			}
		case opApply:
			if x.apS != dNone && x.apD != dNone && !x.spent {
				x.spent = true
				if x.apS == dCommit {
					s.res.CrossC++
					s.res.LatX = append(s.res.LatX, t-x.t0)
					if t-x.t0 <= 30 {
						s.res.CrossIn30++
					}
				} else {
					s.res.CrossA++
				}
			}
		}
	}
}

func (s *Sim) certDelay(k int, honest float64) float64 {
	best := math.Inf(1)
	for i := 0; i < k; i++ {
		d := s.delay()
		if s.r.f() < honest && d < best {
			best = d
		}
	}
	if math.IsInf(best, 1) {
		best = 1
	}
	b := float64(k) * (200 + 64*math.Floor(2*float64(s.p.N)/3+1))
	s.res.Msgs += float64(k)
	s.res.XMsgs += float64(k)
	s.res.Bytes += b
	s.res.XBytes += b
	return best + s.tv*math.Floor(2*float64(s.p.N)/3+1)
}

func (s *Sim) voted(t float64, tx, sh int32) {
	x := &s.txs[tx]
	h := 1 - s.p.F
	k := 2*((s.p.N-1)/3) + 1
	src := sh == int32(x.src)
	switch s.p.Commit {
	case "sbac":
		if x.vS == dAbort || x.vD == dAbort {
			s.known(t, x, tx, dAbort, k, h*h)
		} else if x.vS == dCommit && x.vD == dCommit {
			s.known(t, x, tx, dCommit, k, h*h)
		}
	case "to2pc":
		d := uint8(dNone)
		if x.vS == dAbort || x.vD == dAbort {
			d = dAbort
		} else if x.vS == dCommit && x.vD == dCommit {
			d = dCommit
		}
		if d != dNone && x.dec == dNone {
			x.dec = d
			for i, z := range []int16{x.src, x.dst} {
				dl := s.certDelay((s.p.N-1)/3+1, h) + s.delay()
				if i == 0 {
					dl += s.lateDecision(t, tx)
				}
				s.at(t+dl, Msg{kind: mOp, sh: int32(z), d: opApply, v: int16(d), tx: tx})
			}
		}
	case "ahl":
		d := x.vS
		if !src {
			d = x.vD + 2
		}
		s.at(t+s.certDelay(k, h*h), Msg{kind: mOp, sh: int32(s.p.K), d: opRefVote, v: int16(d), tx: tx})
	case "mad":
		if x.dec != dNone {
			return
		}
		in := s.inst(tx)
		if src {
			in.certS = true
		} else {
			in.certD = true
		}
		co := in.ids[s.coord(tx, 1)]
		s.at(t+s.certDelay((s.p.N-1)/3+1, h), Msg{kind: xVote, to: co, tx: tx, v: 1})
		for i, id := range in.ids {
			if (i < s.p.N) == src && !s.vals[id].byz {
				s.xJoin(t+s.delay(), tx, i, 1)
			}
		}
	}
}

func (s *Sim) known(t float64, x *Tx, tx int32, d uint8, k int, h float64) {
	if x.dec != dNone {
		return
	}
	x.dec = d
	for i, z := range []int16{x.src, x.dst} {
		dl := s.certDelay(k, h)
		if i == 0 {
			dl += s.lateDecision(t, tx)
		}
		s.at(t+dl, Msg{kind: mOp, sh: int32(z), d: opApply, v: int16(d), tx: tx})
	}
}

func (s *Sim) refDecide(t float64, tx int32, d uint8) {
	x := &s.txs[tx]
	x.refDone = true
	s.known(t, x, tx, d, 2*((s.p.N-1)/3)+1, (1-s.p.F)*(1-s.p.F))
}

func (s *Sim) xGlobal(m Msg) {
	x := &s.txs[m.tx]
	if m.kind == xRefTO {
		if !x.refDone {
			s.queueOp(int32(s.p.K), Op{opRefAbort, 0, m.tx})
		}
		return
	}
	if x.resv == 1 {
		s.queueOp(int32(x.src), Op{opRelease, 0, m.tx})
	}
}

func (s *Sim) coord(tx int32, v int16) int { return (int(tx)*31 + int(v)*17) % (2 * s.p.N) }

func (s *Sim) inst(tx int32) *XInst {
	x := &s.txs[tx]
	if x.x == nil {
		n := 2 * s.p.N
		in := &XInst{mem: make([]XMem, n), q: int16(2*n/3 + 1)}
		in.ids = append(append(make([]int32, 0, n), s.mem[x.src]...), s.mem[x.dst]...)
		x.x = in
	}
	return x.x
}

func (s *Sim) xJoin(t float64, tx int32, i int, v int16) {
	in := s.txs[tx].x
	m := &in.mem[i]
	if m.on || m.done {
		return
	}
	m.on, m.v = true, v
	s.xTimer(t, tx, i, v)
}
func (s *Sim) xTimer(t float64, tx int32, i int, v int16) {
	e := float64(v - 1)
	if s.p.XPer > 0 {
		e = float64((int(v) - 1) / s.p.XPer)
	}
	s.at(t+s.p.XTimeout*math.Pow(2, e), Msg{kind: xTimer, to: s.txs[tx].x.ids[i], tx: tx, v: v, h: int32(i)})
}
func (in *XInst) coord(v int16) *XCo {
	for i := range in.co {
		if in.co[i].v == v {
			return &in.co[i]
		}
	}
	in.co = append(in.co, XCo{v: v})
	return &in.co[len(in.co)-1]
}

func (s *Sim) xCast(t float64, from int32, in *XInst, m Msg, bytes float64) {
	m.from = from
	for i, id := range in.ids {
		m.to, m.h = id, int32(i)
		s.send(t, m, bytes)
	}
}

func (s *Sim) xPropose(t float64, v *Val, tx int32, vw int16) {
	x := &s.txs[tx]
	in := x.x
	c := in.coord(vw)
	if c.proposed {
		return
	}
	d := uint8(dNone)
	switch {
	case vw > 1 && c.hiV > 0 && s.p.Rules.Carry:
		d = c.hiD
	case in.certS && in.certD && x.vS == dCommit && x.vD == dCommit:
		d = dCommit
	case x.vS == dAbort || x.vD == dAbort || vw > 1:
		d = dAbort
	default:
		return
	}
	c.proposed = true
	size := 200 + 2*64*math.Floor(2*float64(s.p.N)/3+1)
	m := Msg{kind: xPropose, tx: tx, v: vw, d: d, lockV: c.hiV}
	if v.byz {
		if s.p.ByzMode == "silent" {
			return
		}
		free := c.hiV == 0 || !s.p.Rules.Carry
		both := free && s.p.Rules.Carry && vw > 1 && in.certS && in.certD && x.vS == dCommit && x.vD == dCommit
		m.from = v.id
		if !s.p.Rules.Carry && vw > 1 {
			d = dAbort
		}
		for i, id := range in.ids {
			m.to, m.h, m.d = id, int32(i), d
			if both && i%2 == 0 {
				m.d = dCommit + dAbort - d
			}
			s.send(t, m, size)
		}
		return
	}
	s.xCast(t, v.id, in, m, size)
}

func (s *Sim) xMsg(t float64, v *Val, m Msg) {
	x := &s.txs[m.tx]
	in := x.x
	if in == nil {
		return
	}
	switch m.kind {
	case xVote:
		if v.byz && s.p.ByzMode == "silent" {
			return
		}
		c := in.coord(1)
		if !c.started {
			c.started = true
			s.xCast(t, v.id, in, Msg{kind: xStart, tx: m.tx, v: 1}, 200+64*43)
		}
		s.xPropose(t, v, m.tx, 1)
	case xStart:
		if v.byz {
			return
		}
		mm := &in.mem[m.h]
		if !mm.on && !mm.done {
			s.xJoin(t, m.tx, int(m.h), m.v)
			if m.v > 1 {
				s.send(t, Msg{kind: xVC, from: v.id, to: in.ids[s.coord(m.tx, m.v)], tx: m.tx, v: m.v, h: m.h}, 200)
			}
		} else if s.p.XPer > 0 && !mm.done && m.v > mm.v {
			mm.v, mm.prep, mm.com = m.v, 0, 0
			s.xTimer(t, m.tx, int(m.h), m.v)
			s.send(t, Msg{kind: xVC, from: v.id, to: in.ids[s.coord(m.tx, m.v)], tx: m.tx, v: m.v, h: m.h, lockV: mm.lockV, d: mm.lockD}, 200+64*86)
		}
	case xTimer:
		mm := &in.mem[m.h]
		if v.byz || mm.done || !mm.on || mm.v != m.v {
			return
		}
		mm.v++
		mm.prep, mm.com = 0, 0
		s.xTimer(t, m.tx, int(m.h), mm.v)
		s.send(t, Msg{kind: xVC, from: v.id, to: in.ids[s.coord(m.tx, mm.v)], tx: m.tx, v: mm.v, h: m.h, lockV: mm.lockV, d: mm.lockD}, 200+64*86)
	case xVC:
		if v.byz && s.p.ByzMode == "silent" {
			return
		}
		c := in.coord(m.v)
		c.nvc++
		if m.lockV > c.hiV && !c.proposed {
			c.hiV, c.hiD = m.lockV, m.d
		}
		if !c.started && int(c.nvc) > (2*s.p.N-1)/3 {
			c.started = true
			s.xCast(t, v.id, in, Msg{kind: xStart, tx: m.tx, v: m.v}, 200+64*43)
		}
		if c.nvc >= in.q {
			s.xPropose(t, v, m.tx, m.v)
		}
	case xPropose, xPC:
		mm := &in.mem[m.h]
		if v.byz {
			if s.p.ByzMode == "equiv" {
				for _, d := range []uint8{dCommit, dAbort} {
					k := uint8(xPrepare)
					if m.kind == xPC {
						k, d = xCommit, m.d
					}
					s.send(t, Msg{kind: k, from: v.id, to: m.from, tx: m.tx, v: m.v, d: d}, 200)
					if m.kind == xPC {
						break
					}
				}
			}
			return
		}
		if mm.done || (mm.on && m.v < mm.v) {
			return
		}
		if !mm.on || m.v > mm.v {
			mm.on, mm.v, mm.prep, mm.com = true, m.v, 0, 0
			s.xTimer(t, m.tx, int(m.h), m.v)
		}
		if m.kind == xPropose {
			if mm.prep == 0 {
				mm.prep = m.d
				s.send(t, Msg{kind: xPrepare, from: v.id, to: m.from, tx: m.tx, v: m.v, d: m.d}, 200)
			}
		} else if mm.com == 0 {
			mm.com, mm.lockV, mm.lockD = m.d, m.v, m.d
			s.send(t, Msg{kind: xCommit, from: v.id, to: m.from, tx: m.tx, v: m.v, d: m.d}, 200)
		}
	case xPrepare, xCommit:
		c := in.coord(m.v)
		if v.byz && s.p.ByzMode == "silent" {
			return
		}
		sz := 200 + 64*float64(in.q)
		if m.kind == xPrepare {
			c.np[m.d]++
			if c.np[m.d] >= in.q && !c.pc[m.d] {
				c.pc[m.d] = true
				s.xCast(t, v.id, in, Msg{kind: xPC, tx: m.tx, v: m.v, d: m.d}, sz)
			}
			return
		}
		c.nc[m.d]++
		if c.nc[m.d] >= in.q && !c.dc[m.d] {
			c.dc[m.d] = true
			if x.dec != dNone && x.dec != m.d {
				s.violate(&s.res.S2)
			}
			if x.dec == dNone {
				x.dec = m.d
			}
			s.xCast(t, v.id, in, Msg{kind: xDC, tx: m.tx, v: m.v, d: m.d}, sz)
		}
	case xDC:
		mm := &in.mem[m.h]
		mm.done = true
		if !v.byz {
			sh := x.src
			if int(m.h) >= s.p.N {
				sh = x.dst
			}
			s.at(t+s.delay(), Msg{kind: mOp, sh: int32(sh), d: opApply, v: int16(m.d), tx: m.tx})
		}
	}
}

func (s *Sim) finish() {
	for i := range s.txs {
		x := &s.txs[i]
		if x.mig && s.p.Rules.R5 && (x.vS == dCommit && x.apD == dNone || s.drain[x.a] == int32(i)) {
			s.res.MigOpen++
		}
		if c := x.t0 >= 10 && x.t0 <= s.p.Dur && !x.mig; c && !x.crossed && x.vS == dNone {
			s.res.PendL++
		} else if c && x.crossed && (x.apS == dNone || x.apD == dNone) && !(x.vS == dAbort && x.vD == dAbort && x.apS == dNone && x.apD == dNone && x.x == nil) {
			s.res.PendX++
		}
		if !x.crossed || x.mig {
			continue
		}
		if x.vD == dCommit && x.apD == dNone {
			s.res.OpenDst++
		}
		if x.apS == dCommit && x.apD == dNone || x.apD == dCommit && x.apS == dNone {
			s.res.OneSided++
		}
		if x.resv == 1 {
			if x.apS != dNone {
				s.res.Stuck++
			} else {
				s.res.Undecided++
			}
		}
	}
	var sum, fl int64
	for _, b := range s.bal {
		sum += b
	}
	for i := range s.txs {
		x := &s.txs[i]
		if x.crossed && !x.mig {
			if x.apS == dCommit && x.apD == dNone {
				fl += x.amt
			}
			if x.apD == dCommit && x.apS == dNone {
				fl -= x.amt
			}
		}
	}
	s.res.Conserve = sum+fl == s.total || s.stop
}

func (s *Sim) lateDecision(t float64, tx int32) float64 {
	if s.p.Attack == "delay-dc" && t < s.p.GST && tx%4 == 0 {
		return 3 * s.p.XTimeout
	}
	return 0
}
