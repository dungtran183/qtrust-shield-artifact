package main

import "math"

const agentEvery = 5.0

type Agent struct {
	arr   int
	sum   float64
	n     int
	ctx   int
	arm   int
	q     [2][2]float64
	seen  [2][2]int
	fresh bool
	r     Rng
}

func (s *Sim) newAgents() {
	s.ag = make([]Agent, s.p.K)
	for i := range s.ag {
		s.ag[i].r, s.ag[i].arm = Rng(s.p.Seed*7919+uint64(i)), s.p.Proto
		s.at(10+float64(i), Msg{kind: mCtl, d: 4, sh: int32(i)})
	}
}

func (s *Sim) learn(sh int32, direct func(int, uint8)) {
	a := &s.ag[sh]
	thr := (s.p.Rate + s.p.RateHi) / 2 * agentEvery
	if !a.fresh {
		r := -30.0
		if a.n > 0 {
			r = -math.Min(a.sum/float64(a.n), 30)
		}
		if s.p.Agent == "poison" {
			r = -r
		}
		a.seen[a.ctx][a.arm]++
		a.q[a.ctx][a.arm] += (r - a.q[a.ctx][a.arm]) * math.Max(0.2, 1/float64(a.seen[a.ctx][a.arm]))
	}
	c := 0
	if float64(a.arr) > thr {
		c = 1
	}
	arm := 0
	if a.q[c][1] > a.q[c][0] {
		arm = 1
	}
	for k := 0; k < 2; k++ {
		if a.seen[c][k] == 0 {
			arm = k
		}
	}
	if a.r.f() < 0.05 {
		arm = a.r.n(2)
	}
	a.fresh = arm != a.arm
	if a.fresh {
		if !s.p.Rules.R2 {
			direct(int(sh), uint8(arm))
		} else {
			s.cmdID++
			s.cmdq[sh] = []Cmd{{k: kSwitch, p: arm, id: s.cmdID, t0: s.now}}
		}
	}
	a.ctx, a.arm, a.arr, a.sum, a.n = c, arm, 0, 0, 0
}
