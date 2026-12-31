package main

import "time"

type Acct struct {
	Bal, Held int64
	Refs      int32
	Frz       uint64
	Res       bool
}
type TxS struct{ Vote, Applied uint8 }

type St struct {
	par  *St
	ac   map[int32]Acct
	tx   map[uint64]TxS
	done map[uint64]bool
	out  []F
	bad  int
	led  Led
	stop bool
	loc  map[uint64]bool
	cr   []uint64
}

func newSt(p *St) *St {
	var l Led
	if p != nil {
		l = p.led
	}
	return &St{led: l, par: p, ac: map[int32]Acct{}, tx: map[uint64]TxS{}, done: map[uint64]bool{}, loc: map[uint64]bool{}}
}
func (s *St) acct(a int32) Acct {
	for p := s; p != nil; p = p.par {
		if x, ok := p.ac[a]; ok {
			return x
		}
	}
	return Acct{}
}
func (s *St) txs(t uint64) TxS {
	for p := s; p != nil; p = p.par {
		if x, ok := p.tx[t]; ok {
			return x
		}
	}
	return TxS{}
}
func (s *St) isDone(k uint64) bool {
	for p := s; p != nil; p = p.par {
		if p.done[k] {
			return true
		}
	}
	return false
}

func (s *St) merge(root *St) {
	for k, v := range s.ac {
		root.ac[k] = v
	}
	for k, v := range s.tx {
		root.tx[k] = v
	}
	for k := range s.done {
		root.done[k] = true
	}
	root.bad += s.bad
	root.led = s.led
	s.ac, s.tx, s.done, s.par = map[int32]Acct{}, map[uint64]TxS{}, map[uint64]bool{}, root
}

func (s *St) admissible(a int32) bool {
	x := s.acct(a)
	return x.Res && x.Frz == 0 && x.Held == 0 && x.Refs == 0
}

func (n *Node) exec(s *St, o *Op, rules bool) bool {
	k := o.key()
	if s.isDone(k) {
		return false
	}
	t := &o.T
	ts := s.txs(t.ID)
	sh := n.sh
	switch o.K {
	case oLocal:
		a, b := s.acct(t.From), s.acct(t.To)
		ok := t.From != t.To && a.Res && b.Res && a.Frz == 0 && b.Frz == 0 && a.Bal-a.Held >= t.Amt
		if ok {
			a.Bal -= t.Amt
			b.Bal += t.Amt
			s.ac[t.From], s.ac[t.To] = a, b
		}
		s.loc[t.ID] = ok
	case oVote:
		if ts.Vote != 0 || ts.Applied != 0 {
			return false
		}
		d, id := uint8(dCommit), t.To
		if t.Src == sh {
			id = t.From
		}
		if t.Mig {
			if t.Src == sh {
				return false
			}
		} else {
			x := s.acct(id)
			if !x.Res || x.Frz != 0 || (t.Src == sh && x.Bal-x.Held < t.Amt) {
				d = dAbort
			} else {
				if t.Src == sh {
					x.Held += t.Amt
				}
				x.Refs++
				s.ac[id] = x
			}
		}
		ts.Vote = d
		s.tx[t.ID] = ts
		s.out = append(s.out, F{K: xVote, Sh: sh, Tx: t.ID, D: d})
	case oMig:
		if t.Src != sh || ts.Vote != 0 || ts.Applied != 0 {
			return false
		}
		if rules {
			t0 := time.Now()
			ok := s.admissible(t.From)
			n.shieldNs += time.Since(t0).Nanoseconds()
			n.shieldN++
			if !ok {
				return false
			}
		}
		x := s.acct(t.From)
		d := uint8(dCommit)
		if !x.Res || x.Frz != 0 {
			d = dAbort
		} else {
			x.Frz = t.ID
			s.ac[t.From] = x
		}
		ts.Vote = d
		s.tx[t.ID] = ts
		s.out = append(s.out, F{K: xVote, Sh: sh, Tx: t.ID, D: d})
	case oApply:
		if ts.Applied != 0 || o.DC == nil || o.DC.K != xCom || o.DC.Tx != t.ID || o.DC.Sh != t.Src || o.DC.In != int32(t.Dst) || !n.certOK(o.DC) {
			return false
		}
		d := o.DC.D
		if ts.Vote == dCommit {
			id := t.To
			if t.Src == sh {
				id = t.From
			}
			x := s.acct(id)
			switch {
			case t.Mig && t.Src == sh:
				if d == dCommit {
					s.out = append(s.out, F{K: xRemoved, Sh: sh, Tx: t.ID, Amt: x.Bal, D: dCommit})
					x = Acct{}
				} else {
					x.Frz = 0
				}
				s.ac[id] = x
			case t.Mig:
			case !x.Res:
				s.bad++
			default:
				x.Refs--
				if t.Src == sh {
					x.Held -= t.Amt
					if d == dCommit {
						x.Bal -= t.Amt
					}
				} else if d == dCommit {
					x.Bal += t.Amt
				}
				if x.Bal < 0 || x.Held < 0 {
					s.bad++
				}
				s.ac[id] = x
			}
			if d == dCommit {
				s.cr = append(s.cr, t.ID)
			}
		} else if d == dCommit {
			s.bad++
		}
		ts.Applied = d
		s.tx[t.ID] = ts
	case oInstall:
		if !t.Mig || t.Dst != sh || ts.Vote != dCommit || ts.Applied == dAbort || o.DC == nil || o.DC.K != xRemoved || o.DC.Tx != t.ID || o.DC.Sh != t.Src || !n.certOK(o.DC) {
			return false
		}
		s.ac[t.From] = Acct{Bal: o.DC.Amt, Res: true}
	}
	s.done[k] = true
	return true
}

func (n *Node) validate(b *Block, par *St, sameInst bool) *St {
	s := newSt(par)
	if sameInst && par.stop {
		if len(b.Ops) > 0 || b.Cmd.On {
			return nil
		}
		s.stop = true
		return s
	}
	rules := n.c.Shield == "full"
	if n.c.R7 {
		held := false
		if s.led, held = n.advance(par.led, b); rules && !holds(b, held, n.proto) {
			return nil
		}
	} else {
		s.led.Mu = b.Mu
	}
	for i := range b.Ops {
		o := &b.Ops[i]
		if !n.txOK(&o.T) || !n.exec(s, o, rules) {
			return nil
		}
	}
	if b.Cmd.On {
		if rules && b.Cmd.P != pPBFT && b.Cmd.P != pJolt {
			return nil
		}
		s.stop = true
	}
	return s
}
