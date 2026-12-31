package main

import (
	"math"
	"time"
)

func (n *Node) q() int { return 2*n.c.N/3 + 1 }

func (n *Node) qp(proto int) int {
	if proto == pWeak {
		return n.c.N/2 + 1
	}
	return n.q()
}
func (n *Node) leader(k int32) int { return n.c.Mem[n.sh][int(k)%n.c.N] }

func (n *Node) reset(newInst bool) {
	n.gen++
	n.view, n.prop, n.prepSent, n.comSent, n.lock, n.lockB = 1, Hash{}, false, false, nil, nil
	n.vcs, n.proposed = map[int32]map[int32]*Msg{}, map[int32]bool{}
	if newInst {
		n.votes = map[string]*Cert{}
		n.h0 = n.h
		n.start = n.last
		n.rnd, n.voted, n.hiQC, n.tcR, n.tcHi, n.tcL, n.fails = 1, 0, nil, 0, 0, nil, 0
		n.finR, n.propR, n.toR, n.comC = 0, 0, 0, nil
	}
	if n.proto == pJolt {
		if newInst {
			n.jtimer()
			n.jlead()
		}
		return
	}
	n.ptimer()
	if n.pleader(1) == n.id {
		h := n.h
		n.after(n.c.Tick, func() {
			if n.h == h {
				n.ppropose(1)
			}
		})
	}
}

func (n *Node) build(parent Hash, par *St, same bool, round, view int32, qc *Cert, tc []*Msg) *Block {
	b := &Block{Sh: n.sh, In: n.inst, Round: round, V: view, H: n.h, Parent: parent, QC: qc}
	if p := n.blocks[parent]; p != nil {
		b.H = p.H + 1
	}
	b.Mu = n.stated(b, tc, par)
	if same && par.stop {
		return b
	}
	s := newSt(par)
	held := false
	if n.c.R7 {
		_, held = n.advance(par.led, b)
	}
	take := func(q []Op) []Op {
		keep := q[:0]
		for _, o := range q {
			if n.root.isDone(o.key()) || (o.K == oVote && n.root.txs(o.T.ID).Applied != 0) {
				continue
			}
			keep = append(keep, o)
			if len(b.Ops) < n.c.Batch && n.exec(s, &o, true) {
				b.Ops = append(b.Ops, o)
			}
		}
		return keep
	}
	n.fast = take(n.fast)
	n.slow = take(n.slow)
	push := n.byz && n.c.ByzMode == "push"
	keep := n.migs[:0]
	for _, t := range n.migs {
		o := Op{K: oMig, T: t}
		if n.root.isDone(o.key()) {
			continue
		}
		if n.exec(s, &o, n.c.Shield != "none" && !push) {
			b.Ops = append(b.Ops, o)
		} else if n.c.Shield != "none" && !push {
			n.refused++
			continue
		}
		keep = append(keep, t)
	}
	n.migs = keep
	for len(n.cmds) > 0 && n.cmds[0].ID <= n.cmdDone {
		n.cmds = n.cmds[1:]
	}
	defy := n.byz && n.c.ByzMode == "defy"
	if n.c.R7 && !defy {
		for len(n.cmds) > 0 && (n.cmds[0].P == n.proto || held && n.cmds[0].P != pPBFT) {
			n.cmdDone, n.cmds = n.cmds[0].ID, n.cmds[1:]
			n.refused++
		}
		if held && n.proto != pPBFT && len(n.cmds) == 0 {
			b.Cmd = Cmd{On: true, P: pPBFT, Auto: true}
			return b
		}
	}
	if defy && n.proto == pPBFT {
		b.Cmd = Cmd{On: true, P: pJolt}
	}
	if len(n.cmds) > 0 && !defy {
		c := n.cmds[0]
		if n.c.Shield == "none" || push || c.P == pPBFT || c.P == pJolt {
			b.Cmd = c
		} else {
			n.cmds = n.cmds[1:]
		}
	}
	return b
}

func (n *Node) store(b *Block) (Hash, *St) {
	h := b.hash()
	if s, ok := n.st[h]; ok {
		return h, s
	}
	par, same := n.root, false
	if b.Parent != n.last {
		p := n.blocks[b.Parent]
		if p == nil || p.In != b.In || n.st[b.Parent] == nil {
			return h, nil
		}
		par, same = n.st[b.Parent], true
	}
	n.blocks[h] = b
	s := n.validate(b, par, same)
	if s == nil {
		n.rejected++
	}
	n.st[h] = s
	return h, s
}

func (n *Node) finalizeTo(h Hash) {
	var ch []Hash
	for p := h; p != n.last; p = n.blocks[p].Parent {
		if n.blocks[p] == nil || n.blocks[p].H < n.h {
			return
		}
		ch = append(ch, p)
	}
	for i := len(ch) - 1; i >= 0; i-- {
		b, s := n.blocks[ch[i]], n.st[ch[i]]
		if s == nil {
			n.fatal("finalized an invalid block")
			return
		}
		s.merge(n.root)
		n.last, n.h, n.finR = ch[i], b.H+1, b.Round
		n.record(b, ch[i], s)
		if b.Cmd.On {
			n.inst++
			n.proto = b.Cmd.P
			if b.Cmd.Auto {
				n.log.Falls = append(n.log.Falls, n.now())
			} else if b.Cmd.ID > 0 {
				n.cmdDone = max(n.cmdDone, b.Cmd.ID)
				n.log.Switch = append(n.log.Switch, SwRec{b.Cmd.ID, n.now(), b.Cmd.T0})
			}
			n.blocks, n.st = map[Hash]*Block{}, map[Hash]*St{}
			n.reset(true)
			n.replay()
			return
		}
	}
	if n.proto != pJolt && len(ch) > 0 {
		n.blocks, n.st = map[Hash]*Block{}, map[Hash]*St{}
		n.reset(false)
		n.replay()
	}
}

func (n *Node) replay() {
	old := n.back
	n.back = nil
	for _, m := range old {
		n.onCons(m)
	}
	if n.proto != pJolt {
		n.progress()
	}
}

func (n *Node) onCons(m *Msg) {
	if m.Sh != n.sh || m.In < n.inst {
		return
	}
	pb := m.K <= kVC
	if m.In > n.inst || (pb && m.H > n.h) {
		n.back = append(n.back, m)
		return
	}
	if pb != (n.proto != pJolt) || (pb && m.H < n.h) {
		return
	}
	if pb {
		n.onPBFT(m)
	} else {
		n.onJolt(m)
	}
}

func (n *Node) cast(m *Msg) {
	n.sign(m)
	for _, i := range n.c.Mem[n.sh] {
		n.send(i, m)
	}
}
func (n *Node) tally(m *Msg) *Cert {
	f := m.F
	rep := n.c.Meas && (m.K == kCom || m.K == kJVote)
	if rep {
		f.Amt = 0
	}
	k := string(f.dig())
	c := n.votes[k]
	if c == nil {
		c = &Cert{F: f}
		n.votes[k] = c
	}
	if k := len(c.Who); rep {
		if c.add(m); len(c.Who) > k {
			c.Rep = append(c.Rep, m.Amt)
		}
		return c
	}
	c.add(m)
	return c
}

func (n *Node) pleader(v int32) int { return n.leader(n.inst + n.h - n.h0 + v - 1) }
func (n *Node) ptimer() {
	g, v := n.gen, n.view
	n.after(n.first(false, n.root.led.Mu)*float64(int(1)<<min(v-1, 6)), func() {
		if n.gen != g || n.view != v {
			return
		}
		n.view++
		n.prop, n.prepSent, n.comSent = Hash{}, false, false
		m := &Msg{F: F{K: kVC, Sh: n.sh, In: n.inst, H: n.h, V: n.view}, QC: n.lock, Block: n.lockB}
		if n.lock != nil {
			m.Amt, m.Blk = int64(n.lock.V), n.lock.Blk
		}
		n.sign(m)
		n.send(n.pleader(n.view), m)
		n.ptimer()
	})
}

func (n *Node) ppropose(v int32) {
	if n.proposed[v] || (n.byz && n.c.ByzMode == "silent") {
		return
	}
	n.proposed[v] = true
	m := &Msg{F: F{K: kProp, Sh: n.sh, In: n.inst, H: n.h, V: v}}
	var hi *Msg
	for _, w := range n.vcs[v] {
		m.List = append(m.List, w)
		if w.Amt > 0 && (hi == nil || w.Amt > hi.Amt) {
			hi = w
		}
	}
	if hi != nil {
		m.Block = hi.Block
	} else {
		m.Block = n.build(n.last, n.root, false, 0, v, n.comC, nil)
	}
	m.Blk = m.Block.hash()
	n.cast(m)
}

func (n *Node) onPBFT(m *Msg) {
	switch m.K {
	case kPrep, kCom:
		n.tally(m)
		n.progress()
	case kVC:
		if n.pleader(m.V) != n.id || m.V < n.view-1 || !n.vcOK(m) {
			return
		}
		if n.vcs[m.V] == nil {
			n.vcs[m.V] = map[int32]*Msg{}
		}
		n.vcs[m.V][m.From] = m
		if len(n.vcs[m.V]) >= n.q() {
			n.ppropose(m.V)
		}
	case kProp:
		b := m.Block
		if b == nil || m.V < n.view || int(m.From) != n.pleader(m.V) || (m.V == n.view && n.prepSent) || b.Parent != n.last || b.H != n.h || b.In != n.inst || b.hash() != m.Blk {
			return
		}
		var hi *Msg
		if m.V > 1 {
			seen := map[int32]bool{}
			for _, w := range m.List {
				if w.K != kVC || w.V != m.V || w.H != m.H || w.In != m.In || w.Sh != m.Sh || seen[w.From] || !n.ok(w) || !n.vcOK(w) {
					return
				}
				seen[w.From] = true
				if w.Amt > 0 && (hi == nil || w.Amt > hi.Amt) {
					hi = w
				}
			}
			if len(seen) < n.q() || (hi != nil && hi.Blk != m.Blk) {
				return
			}
		}
		if hi == nil && (b.Round != 0 || b.V != m.V || b.Mu != n.stated(b, nil, n.root)) {
			return
		}
		if m.V > n.view {
			n.view, n.comSent = m.V, false
			n.ptimer()
		}
		if _, s := n.store(b); s == nil {
			return
		}
		n.prop, n.prepSent, n.propAt = m.Blk, true, time.Now()
		n.cast(&Msg{F: F{K: kPrep, Sh: n.sh, In: n.inst, H: n.h, V: n.view, Blk: m.Blk}})
		n.progress()
	}
}
func (n *Node) vcOK(m *Msg) bool {
	if n.c.Shard[m.From] != int(n.sh) {
		return false
	}
	if m.Amt == 0 {
		return m.QC == nil
	}
	return m.QC != nil && m.QC.K == kPrep && m.QC.H == m.H && m.QC.In == m.In && m.QC.Sh == m.Sh && int64(m.QC.V) == m.Amt && m.QC.Blk == m.Blk && m.Block != nil && m.Block.hash() == m.Blk && n.certOK(m.QC)
}

func (n *Node) progress() {
	qp := n.qp(n.proto)
	if n.prepSent && !n.comSent {
		f := F{K: kPrep, Sh: n.sh, In: n.inst, H: n.h, V: n.view, Blk: n.prop}
		if c := n.votes[string(f.dig())]; c != nil && len(c.Who) >= qp {
			n.comSent = true
			n.lock, n.lockB = c.copy(), n.blocks[n.prop]
			f.K, f.Amt = kCom, n.report()
			n.cast(&Msg{F: f})
		}
	}
	for _, c := range n.votes {
		if c.K == kCom && c.H == n.h && c.In == n.inst && len(c.Who) >= qp && n.st[c.Blk] != nil {
			for k, d := range n.votes {
				if d.H <= n.h && d.In == n.inst {
					delete(n.votes, k)
				}
			}
			if n.c.Meas {
				if n.prepSent && n.prop == c.Blk && n.view == c.V {
					n.sample(time.Since(n.propAt), 2, 0)
				}
				n.comC = c.copy()
			}
			n.finalizeTo(c.Blk)
			return
		}
	}
}
func (c *Cert) copy() *Cert {
	return &Cert{F: c.F, Rep: append([]int64(nil), c.Rep...), Who: append([]int32(nil), c.Who...), Sig: append([][]byte(nil), c.Sig...)}
}

func (n *Node) jleader(r int32) int { return n.leader(n.inst + r - 1) }
func (n *Node) jtimer() {
	in, r := n.inst, n.rnd
	d := n.c.Timeout * float64(int(1)<<min(n.fails, 6))
	if n.c.Rota {
		d = n.first(true, n.muJ()) * math.Pow(2, float64((r-n.finR)/int32(n.c.N)))
	}
	n.after(d, func() {
		if n.inst != in || n.rnd != r {
			return
		}
		n.fails++
		n.voted = max(n.voted, r)
		if n.toR != r {
			n.toR, n.toAt = r, time.Now()
		}
		m := &Msg{F: F{K: kTO, Sh: n.sh, In: in, V: r, H: int32(n.report())}, QC: n.hiQC}
		if n.hiQC != nil {
			m.Amt = int64(n.hiQC.V)
		}
		n.cast(m)
		n.jtimer()
	})
}
func (n *Node) jlead() {
	if n.jleader(n.rnd) != n.id {
		return
	}
	in, r := n.inst, n.rnd
	n.after(n.c.Tick, func() {
		if n.inst == in && n.rnd == r {
			n.jpropose()
		}
	})
}
func (n *Node) jpropose() {
	r := n.rnd
	if n.proposed[r] || (n.byz && n.c.ByzMode == "silent") {
		return
	}
	hr := int32(0)
	par, st, same := n.start, n.root, false
	if n.hiQC != nil {
		hr, par = n.hiQC.V, n.hiQC.Blk
		if par != n.last {
			st, same = n.st[par], true
		}
	}
	if st == nil {
		return
	}
	m := &Msg{F: F{K: kJProp, Sh: n.sh, In: n.inst, V: r}}
	if hr != r-1 {
		if n.tcR != r-1 {
			return
		}
		m.List = n.tcL
	}
	n.proposed[r] = true
	m.Block = n.build(par, st, same, r, 0, n.hiQC, m.List)
	if n.byz && n.c.ByzMode == "defy" {
		if _, held := n.advance(st.led, m.Block); !held || !n.c.R7 {
			return
		}
	}
	m.Blk = m.Block.hash()
	n.cast(m)
}

func (n *Node) qcOK(c *Cert) bool {
	return c.K == kJVote && c.In == n.inst && c.Sh == n.sh && n.certOK(c)
}

func (n *Node) learn(c *Cert) bool {
	if c == nil || !n.qcOK(c) {
		return true
	}
	b := n.blocks[c.Blk]
	if b == nil {
		return true
	}
	if n.hiQC == nil || c.V > n.hiQC.V {
		n.hiQC = c
	}
	in := n.inst
	if c.V+1 > n.rnd {
		n.rnd, n.fails = c.V+1, 0
		n.jtimer()
		n.jlead()
	}
	if b.QC != nil && b.QC.V+1 == b.Round && b.H > n.h {
		s := n.st[b.Parent]
		if s != nil && s.stop {
			n.cast(&Msg{F: F{K: kFinal, Sh: n.sh, In: in, V: c.V}, QC: c, Block: b})
		}
		n.finalizeTo(b.Parent)
	}
	return n.inst == in
}

func (n *Node) tcOK(l []*Msg, r int32) (int32, bool) {
	seen, hi := map[int32]bool{}, int32(0)
	for _, w := range l {
		if w.K != kTO || w.V != r || w.In != n.inst || w.Sh != n.sh || seen[w.From] || n.c.Shard[w.From] != int(n.sh) || !n.ok(w) {
			return 0, false
		}
		seen[w.From] = true
		hi = max(hi, int32(w.Amt))
	}
	return hi, len(seen) >= n.q()
}
func (n *Node) byTC(l []*Msg, r, hi int32) {
	if r+1 <= n.rnd {
		return
	}
	n.rnd, n.tcR, n.tcHi, n.tcL = r+1, r, hi, l
	n.jtimer()
	n.jlead()
}

func (n *Node) onJolt(m *Msg) {
	switch m.K {
	case kFinal, kJProp:
		b := m.Block
		if b == nil || b.In != n.inst {
			return
		}
		if b.QC != nil && !n.learn(b.QC) {
			return
		}
		if m.K == kFinal {
			n.store(b)
			n.learn(m.QC)
			return
		}
		h := b.hash()
		if h != m.Blk || b.Round != m.V || int(m.From) != n.jleader(m.V) {
			return
		}
		pr := int32(0)
		if b.QC != nil {
			pr = b.QC.V
			if b.QC.Blk != b.Parent {
				return
			}
		} else if b.Parent != n.start {
			return
		}
		if m.V == n.propR+1 && n.c.Meas && m.V > 1 {
			n.sample(time.Since(n.propAt), 2, n.c.Tick)
		}
		if m.V > n.propR {
			n.propR, n.propAt = m.V, time.Now()
		}
		tc := false
		if len(m.List) > 0 {
			if hi, ok := n.tcOK(m.List, m.V-1); ok && pr >= hi {
				tc = true
				n.byTC(m.List, m.V-1, hi)
			}
		}
		_, s := n.store(b)
		just := m.List
		if pr == m.V-1 {
			just = nil
		}
		par := n.root
		if p := n.st[b.Parent]; p != nil {
			par = p
		}
		if s != nil && m.V == n.rnd && m.V > n.voted && (pr == m.V-1 || tc) && b.Mu == n.stated(b, just, par) {
			n.voted = m.V
			v := &Msg{F: F{K: kJVote, Sh: n.sh, In: n.inst, V: m.V, Blk: h, Amt: n.report()}}
			n.sign(v)
			n.send(n.jleader(m.V+1), v)
		}
		f := F{K: kJVote, Sh: n.sh, In: n.inst, V: m.V, Blk: h}
		if c := n.votes[string(f.dig())]; c != nil && len(c.Who) >= n.q() {
			n.learn(c.copy())
		}
	case kJVote:
		if n.c.Shard[m.From] != int(n.sh) {
			return
		}
		if c := n.tally(m); len(c.Who) == n.q() && n.blocks[m.Blk] != nil {
			n.learn(c.copy())
		}
	case kTO:
		if n.c.Shard[m.From] != int(n.sh) || !n.learn(m.QC) {
			return
		}
		if m.V < n.rnd {
			if int(m.From) != n.id {
				r := &Msg{F: F{K: kSync, Sh: n.sh, In: n.inst, V: n.rnd}, QC: n.hiQC}
				if n.tcR == n.rnd-1 {
					r.List = n.tcL
				}
				n.sign(r)
				n.send(int(m.From), r)
			}
			return
		}
		if n.vcs[m.V] == nil {
			n.vcs[m.V] = map[int32]*Msg{}
		}
		n.vcs[m.V][m.From] = m
		if len(n.vcs[m.V]) >= n.q() {
			var l []*Msg
			hi := int32(0)
			for _, w := range n.vcs[m.V] {
				l = append(l, w)
				hi = max(hi, int32(w.Amt))
			}
			if n.toR == m.V && n.c.Meas {
				n.sample(time.Since(n.toAt), 1, 0)
			}
			n.byTC(l, m.V, hi)
		}
	case kSync:
		if !n.learn(m.QC) || len(m.List) == 0 {
			return
		}
		if hi, ok := n.tcOK(m.List, m.V-1); ok {
			n.byTC(m.List, m.V-1, hi)
		}
	}
}
