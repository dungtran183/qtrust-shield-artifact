package main

type XI struct {
	t       Tx
	v       int32
	on      bool
	mine    *Msg
	votes   map[int16]map[uint8]*Cert
	vc      map[int32]map[int32]*Msg
	prep    map[[2]int32]*Cert
	com     map[[2]int32]*Cert
	props   map[int32]bool
	prepped map[int32]bool
	lock    *Cert
	dc      *Cert
}

func (n *Node) xi(id uint64) *XI {
	x := n.x[id]
	if x == nil {
		x = &XI{v: 1, votes: map[int16]map[uint8]*Cert{}, vc: map[int32]map[int32]*Msg{}, prep: map[[2]int32]*Cert{}, com: map[[2]int32]*Cert{}, props: map[int32]bool{}, prepped: map[int32]bool{}}
		n.x[id] = x
	}
	return x
}
func (n *Node) xmem(t *Tx) []int {
	return append(append([]int(nil), n.c.Mem[t.Src]...), n.c.Mem[t.Dst]...)
}
func (n *Node) coord(t *Tx, v int32) int {
	m := n.xmem(t)
	return m[(t.ID*2654435761+uint64(v))%uint64(len(m))]
}
func (n *Node) qx() int { return 4*n.c.N/3 + 1 }

func (n *Node) xjoin(t Tx, f F) {
	x := n.xi(t.ID)
	x.t = t
	m := &Msg{F: f, T: &t}
	n.sign(m)
	x.mine = m
	n.send(n.coord(&t, x.v), m)
	if !x.on {
		x.on = true
		n.xtimer(x)
	}
}
func (n *Node) xtimer(x *XI) {
	v := x.v
	n.after(n.c.XTimeout*float64(int(1)<<min(v-1, 6)), func() {
		if x.dc == nil && x.v == v {
			n.xenter(x, v+1)
		}
	})
}

func (n *Node) xenter(x *XI, v int32) {
	x.on, x.v = true, v
	m := &Msg{F: F{K: xVC, Tx: x.t.ID, V: v}, T: &x.t, QC: x.lock}
	if x.lock != nil {
		m.Amt, m.D = int64(x.lock.V), x.lock.D
	}
	if x.mine != nil {
		m.List = []*Msg{x.mine}
	}
	n.sign(m)
	n.xcast(x, m)
	n.xtimer(x)
}

func (n *Node) xsee(x *XI, v int32) {
	if v > x.v || !x.on {
		x.on, x.v = true, max(x.v, v)
		n.xtimer(x)
	}
}

func add(m map[[2]int32]*Cert, k [2]int32, msg *Msg) *Cert {
	c := m[k]
	if c == nil {
		c = &Cert{F: msg.F}
		m[k] = c
	}
	c.add(msg)
	return c
}
func (c *Cert) add(m *Msg) {
	for _, w := range c.Who {
		if w == m.From {
			return
		}
	}
	c.Who, c.Sig = append(c.Who, m.From), append(c.Sig, m.Sig)
}

func (n *Node) xvote(x *XI, m *Msg) {
	if n.c.Shard[m.From] != int(m.Sh) || (m.Sh != x.t.Src && m.Sh != x.t.Dst) {
		return
	}
	if x.votes[m.Sh] == nil {
		x.votes[m.Sh] = map[uint8]*Cert{}
	}
	c := x.votes[m.Sh][m.D]
	if c == nil {
		c = &Cert{F: m.F}
		x.votes[m.Sh][m.D] = c
	}
	c.add(m)
}

func (n *Node) ground(x *XI) (uint8, []*Cert) {
	ab := func(sh int16, d uint8) *Cert {
		if c := x.votes[sh][d]; c != nil && len(c.Who) >= n.q() {
			return c
		}
		return nil
	}
	for _, sh := range []int16{x.t.Src, x.t.Dst} {
		if c := ab(sh, dAbort); c != nil {
			return dAbort, []*Cert{c.copy()}
		}
	}
	a, b := ab(x.t.Src, dCommit), ab(x.t.Dst, dCommit)
	if a != nil && b != nil {
		return dCommit, []*Cert{a.copy(), b.copy()}
	}
	return 0, nil
}

func (n *Node) xpropose(x *XI, v int32) {
	if x.props[v] || n.coord(&x.t, v) != n.id || x.dc != nil {
		return
	}
	m := &Msg{F: F{K: xProp, Tx: x.t.ID, V: v}, T: &x.t}
	d, cs := n.ground(x)
	if v == 1 {
		if d == 0 {
			return
		}
		m.D, m.Certs = d, cs
	} else {
		if len(x.vc[v]) < n.qx() {
			return
		}
		var hi *Msg
		for _, w := range x.vc[v] {
			m.List = append(m.List, w)
			if w.QC != nil && (hi == nil || w.Amt > hi.Amt) {
				hi = w
			}
		}
		switch {
		case hi != nil:
			m.D = hi.D
		case d != 0:
			m.D, m.Certs = d, cs
		default:
			m.D = dAbort
		}
	}
	x.props[v] = true
	n.sign(m)
	n.xcast(x, m)
}
func (n *Node) xcast(x *XI, m *Msg) {
	for _, i := range n.xmem(&x.t) {
		n.send(i, m)
	}
}

func (n *Node) justified(x *XI, m *Msg) bool {
	if m.V > 1 {
		seen := map[int32]bool{}
		var hi *Msg
		for _, w := range m.List {
			if w.K != xVC || w.Tx != m.Tx || w.V != m.V || seen[w.From] || !n.member(x, w.From) || !n.ok(w) {
				return false
			}
			if w.QC != nil {
				if w.QC.K != xPrep || w.QC.Tx != m.Tx || w.QC.D != w.D || int64(w.QC.V) != w.Amt || !n.certOK(w.QC) {
					return false
				}
				if hi == nil || w.Amt > hi.Amt {
					hi = w
				}
			} else if w.Amt != 0 {
				return false
			}
			seen[w.From] = true
		}
		if len(seen) < n.qx() {
			return false
		}
		if hi != nil {
			return hi.D == m.D
		}
		if m.D == dAbort {
			return true
		}
	}
	got := map[int16]bool{}
	for _, c := range m.Certs {
		if c.K != xVote || c.Tx != m.Tx || c.D != m.D || (c.Sh != x.t.Src && c.Sh != x.t.Dst) || !n.certOK(c) {
			return false
		}
		got[c.Sh] = true
	}
	return (m.D == dAbort && len(got) >= 1) || (m.D == dCommit && len(got) == 2)
}
func (n *Node) member(x *XI, i int32) bool {
	s := int16(n.c.Shard[i])
	return s == x.t.Src || s == x.t.Dst
}

func (n *Node) onX(m *Msg) {
	x := n.xi(m.Tx)
	if m.T != nil && x.t.ID == 0 {
		if !n.txOK(m.T) || m.T.ID != m.Tx {
			return
		}
		x.t = *m.T
	}
	if x.t.ID == 0 || !n.member(x, m.From) {
		return
	}
	if x.dc != nil {
		if m.K == xVC && int(m.From) != n.id {
			n.send(int(m.From), &Msg{F: F{K: xDC, Tx: m.Tx}, T: &x.t, QC: x.dc, From: int32(n.id)})
		}
		return
	}
	switch m.K {
	case xVote:
		n.xvote(x, m)
		n.xpropose(x, 1)
	case xVC:
		for _, w := range m.List {
			if w.K == xVote && w.Tx == m.Tx && w.From == m.From && n.ok(w) {
				n.xvote(x, w)
			}
		}
		if x.vc[m.V] == nil {
			x.vc[m.V] = map[int32]*Msg{}
		}
		x.vc[m.V][m.From] = m
		if m.V > x.v && len(x.vc[m.V]) >= (2*n.c.N+2)/3 {
			n.xenter(x, m.V)
		}
		n.xpropose(x, m.V)
	case xProp:
		if int(m.From) != n.coord(&x.t, m.V) || m.V < x.v || x.prepped[m.V] || !n.justified(x, m) {
			return
		}
		n.xsee(x, m.V)
		x.prepped[m.V] = true
		r := &Msg{F: F{K: xPrep, Sh: x.t.Src, In: int32(x.t.Dst), Tx: m.Tx, V: m.V, D: m.D}}
		n.sign(r)
		n.send(int(m.From), r)
	case xPrep, xCom:
		mp := x.prep
		if m.K == xCom {
			mp = x.com
		}
		c := add(mp, [2]int32{m.V, int32(m.D)}, m)
		if len(c.Who) == n.qx() {
			k := uint8(xPC)
			if m.K == xCom {
				k = xDC
			}
			cc := &Cert{F: c.F, Who: append([]int32(nil), c.Who...), Sig: append([][]byte(nil), c.Sig...)}
			n.xcast(x, &Msg{F: F{K: k, Tx: m.Tx, V: m.V}, T: &x.t, QC: cc, From: int32(n.id)})
		}
	case xPC:
		if m.QC == nil || m.QC.K != xPrep || m.QC.Tx != m.Tx || m.QC.V < x.v || !n.certOK(m.QC) {
			return
		}
		n.xsee(x, m.QC.V)
		x.lock = m.QC
		r := &Msg{F: F{K: xCom, Sh: x.t.Src, In: int32(x.t.Dst), Tx: m.Tx, V: m.QC.V, D: m.QC.D}}
		n.sign(r)
		n.send(n.coord(&x.t, m.QC.V), r)
	case xDC:
		if m.QC == nil || m.QC.K != xCom || m.QC.Tx != m.Tx || !n.certOK(m.QC) {
			return
		}
		x.dc = m.QC
		n.fast = append(n.fast, Op{K: oApply, T: x.t, DC: m.QC})
	}
}

func (n *Node) onRemoved(m *Msg) {
	x := n.xi(m.Tx)
	if m.T == nil || !n.txOK(m.T) || !m.T.Mig || m.T.ID != m.Tx || m.Sh != m.T.Src || n.c.Shard[m.From] != int(m.Sh) {
		return
	}
	c := add(x.com, [2]int32{-1, int32(m.Amt)}, m)
	if len(c.Who) == n.q() {
		n.fast = append(n.fast, Op{K: oInstall, T: *m.T, DC: &Cert{F: c.F, Who: append([]int32(nil), c.Who...), Sig: append([][]byte(nil), c.Sig...)}})
	}
}
