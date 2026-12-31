package main

import (
	"math"
	"sort"
	"time"
)

const (
	floorTO = 2.5
	measF   = 1.25
	measW   = 5
)

type Led struct {
	Win, Cnt, Until int32
	Mu              int64
}

func (n *Node) turn(jolt bool, mu int64) float64 {
	c := 3.0
	if jolt {
		c = 2
	}
	return n.c.Tick + c*float64(mu)/1e6
}

func (n *Node) first(jolt bool, mu int64) float64 {
	if !n.c.Meas {
		return n.c.Timeout
	}
	return math.Max(n.c.Timeout, measF*n.turn(jolt, mu))
}

func (n *Node) advance(l Led, b *Block) (Led, bool) {
	jolt := b.Round > 0
	w := (b.H - 1) / int32(n.c.Epoch)
	if w > l.Win {
		l.Win, l.Cnt = w, 0
	}
	f := b.V - 1
	if jolt {
		pr := int32(0)
		if b.QC != nil {
			pr = b.QC.V
		}
		f = b.Round - pr - 1
	}
	if f > 0 && n.c.Meas && (b.Mu == 0 || n.first(jolt, l.Mu) < n.turn(jolt, b.Mu)) {
		f = 0
	}
	l.Cnt += f
	if l.Cnt > 0 {
		l.Until = w + 2
	}
	l.Mu = b.Mu
	return l, l.Until > w
}

func holds(b *Block, held bool, proto int) bool {
	if b.Cmd.On && b.Cmd.P == proto {
		return false
	}
	if !held {
		return !b.Cmd.Auto
	}
	if b.Cmd.On && b.Cmd.P != pPBFT {
		return false
	}
	return proto == pPBFT || b.Cmd.On
}

func med(x []int64) int64 {
	if len(x) == 0 {
		return 0
	}
	y := append([]int64(nil), x...)
	sort.Slice(y, func(i, j int) bool { return y[i] < y[j] })
	return y[(len(y)-1)/2]
}

func (n *Node) stated(b *Block, tc []*Msg, par *St) int64 {
	c := b.QC
	switch {
	case !n.c.Meas:
		return 0
	case b.Round > 0 && len(tc) > 0:
		var x []int64
		for _, w := range tc {
			x = append(x, int64(w.H))
		}
		return med(x)
	case b.Round == 0 && c != nil && (c.K != kCom || c.H != b.H-1 || c.In != b.In || c.Sh != b.Sh || c.Blk != b.Parent || !n.certOK(c)):
		return -1
	case c != nil:
		return med(c.Rep)
	}
	return par.led.Mu
}

func (n *Node) sample(d time.Duration, turns float64, pause float64) {
	x := int64((d.Seconds() - pause) / turns * 1e6)
	n.est = append(n.est, max(x, 1))
	if len(n.est) > measW {
		n.est = n.est[1:]
	}
}
func (n *Node) report() int64 {
	if !n.c.Meas {
		return 0
	}
	return min(med(n.est), int64(math.MaxInt32))
}

func (n *Node) muJ() int64 {
	if n.tcR > 0 && n.tcR == n.rnd-1 {
		var x []int64
		for _, w := range n.tcL {
			x = append(x, int64(w.H))
		}
		return med(x)
	}
	if n.hiQC != nil {
		if s := n.st[n.hiQC.Blk]; s != nil {
			return s.led.Mu
		}
	}
	return n.root.led.Mu
}
