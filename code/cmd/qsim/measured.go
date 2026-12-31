package main

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

const (
	pause = 0.2
	floor = 2.5
)

var measF, measW = 1.25, 5

func (s *Sim) sample(v *Val, d float64) {
	if !s.p.Meas || v.byz {
		return
	}
	v.est = append(v.est, math.Max(d, 0))
	if len(v.est) > measW {
		v.est = v.est[1:]
	}
	v.med = median(v.est)
}

func median(x []float64) float64 {
	y := append([]float64(nil), x...)
	sort.Float64s(y)
	return y[(len(y)-1)/2]
}

func (s *Sim) reported(v *Val) float32 {
	if v.byz {
		return 3600
	}
	return float32(v.med)
}

func (s *Sim) report(v *Val, m Msg) {
	if !s.p.Meas {
		return
	}
	if v.repB != m.blk || len(v.reps) == 0 {
		v.repB, v.reps = m.blk, v.reps[:0]
	}
	if len(v.reps) < int(s.quorum(pPBFT, s.p.N)) {
		v.reps = append(v.reps, float64(m.rep))
	}
}

func (s *Sim) timeouts(t float64, v *Val, r int32) {
	if !s.p.Meas {
		return
	}
	if v.toR == r {
		s.sample(v, t-v.toAt)
	}
	var x []float64
	for i := range v.vcs {
		if int32(v.vcs[i].v) == r {
			x = append(x, float64(v.vcs[i].rep))
		}
	}
	v.tcM, v.tcMR = median(x), r
}

func (s *Sim) parentDelay(v *Val, parent int32) float64 {
	switch {
	case !s.p.Meas:
		return 0
	case v.proto == pJolt && v.tcMR >= 0 && v.tcMR == v.rnd-1:
		return v.tcM
	case v.repB == parent && len(v.reps) == int(s.quorum(pPBFT, s.p.N)):
		return median(v.reps)
	}
	return s.ledgerDelay(parent)
}

func (s *Sim) ledgerDelay(blk int32) float64 {
	if blk < 0 || int(blk) >= len(s.blocks) {
		return 0
	}
	return s.blocks[blk].m
}

func turn(jolt bool, m float64) float64 {
	if jolt {
		return pause + 2*m
	}
	return pause + 3*m
}

func (s *Sim) first(v *Val) float64 {
	if !s.p.Meas {
		return floor
	}
	m := s.ledgerDelay(v.last)
	if v.proto == pJolt {
		m = s.ledgerDelay(v.hiQ)
		if v.tcMR >= 0 && v.tcMR == v.rnd-1 {
			m = v.tcM
		}
	}
	return math.Max(floor, measF*turn(v.proto == pJolt, m))
}

func (s *Sim) evidence(b *Block) int32 {
	n := s.failed(b)
	if n > 0 && s.p.Meas {
		j := b.round > 0
		if b.m == 0 || math.Max(floor, measF*turn(j, s.ledgerDelay(b.parent))) < turn(j, b.m) {
			return 0
		}
	}
	return n
}

func (s *Sim) wait(v *Val) float64 {
	if !v.byz || s.p.ByzMode != "late" {
		return pause
	}
	for _, id := range s.mem[v.sh] {
		if w := &s.vals[id]; !w.byz {
			return 0.6 * s.first(w)
		}
	}
	return pause
}

func marms(p Params, name string, guard int, only ...string) []Params {
	var ps []Params
	for _, a := range only {
		q := p
		q.Name = name + "/" + a
		q.Rota = a != "off" && a != "idle"
		q.Meas = a == "noR7" || a == "all"
		if a == "fixed" || a == "all" {
			q.Guard = guard
		}
		ps = append(ps, q)
	}
	return ps
}

func measBase(x, f float64) Params {
	p := base()
	p.Proto, p.Accts, p.StateMB, p.EpochH, p.Dur, p.Drain, p.Rate = pJolt, 10000, 100, 60, 180, 1800, 60
	p.ByzMode, p.Streams, p.F = "silent", true, f
	if x != 1 {
		p.Slow, p.XTimeout = x, 4*x
	}
	return p
}

func measSlow(guard int) []Params {
	var ps []Params
	for _, x := range []float64{3, 5, 10, 20} {
		for _, f := range []float64{0, 0.10} {
			ps = append(ps, marms(measBase(x, f), "x"+num(x)+"/F"+num(f), guard, "off", "rota", "fixed", "noR7", "all")...)
		}
	}
	return ps
}

func measStep(guard int) []Params {
	var ps []Params
	for _, f := range []float64{0, 0.10} {
		p := measBase(10, f)
		p.SlowAt = 60
		ps = append(ps, marms(p, "step10/F"+num(f), guard, "off", "rota", "fixed", "noR7", "all")...)
		p.EpochH = 0
		ps = append(ps, marms(p, "step10-noepoch/F"+num(f), guard, "off", "rota", "fixed", "noR7", "all")...)
	}
	return ps
}

func measLate(guard int) []Params {
	var ps []Params
	for _, x := range []float64{1, 10} {
		p := measBase(x, 0.10)
		p.ByzMode = "late"
		ps = append(ps, marms(p, "x"+num(x), guard, "off", "rota", "fixed", "noR7", "all")...)
	}
	return ps
}

func measHostile(guard int) []Params {
	var ps []Params
	for _, p := range guarded(guard) {
		if p.F == 0 || p.Guard > 0 || !strings.HasPrefix(p.Name, "hostile/") {
			continue
		}
		h := strings.Split(p.Name, "/")[1]
		for _, x := range []float64{1, 10} {
			q := p
			if x != 1 {
				if h == "all" {
					continue
				}
				q.Slow, q.XTimeout, q.Drain = x, 4*x, 1800
			}
			n := h + "/x" + num(x)
			if h == "idle" {
				ps = append(ps, marms(q, n, guard, "idle")...)
				if x != 1 {
					ps = append(ps, marms(q, n, guard, "noR7")...)
				}
			} else {
				ps = append(ps, marms(q, n, guard, "off", "fixed", "all")...)
			}
		}
	}
	return ps
}

func measRest(guard int) []Params {
	var ps []Params
	for _, p := range guarded(guard) {
		if p.F > 0 && p.Guard == 0 && strings.HasPrefix(p.Name, "benign/any/") {
			ps = append(ps, marms(p, "benign", guard, "fixed", "all")...)
		}
	}
	for _, p := range onset(guard) {
		if p.Name == "any" {
			ps = append(ps, marms(p, "onset", guard, "fixed", "all")...)
		}
	}
	for _, p := range priceR7(guard) {
		if strings.HasPrefix(p.Name, "jolteon/") {
			p.Drain = 900
			ps = append(ps, marms(p, "price"+p.Name[7:], guard, "fixed", "all")...)
		}
	}
	return ps
}

func measGate(n, guard int) []Params {
	ps := rotaGate(n, guard)
	for i := range ps {
		ps[i].Meas = true
	}
	return ps
}

func num(x float64) string { return strconv.FormatFloat(x, 'g', -1, 64) }
