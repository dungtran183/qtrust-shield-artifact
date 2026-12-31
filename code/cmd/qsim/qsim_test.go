package main

import (
	"reflect"
	"sync"
	"testing"
)

func run(p Params, seed uint64) *Res {
	p.Seed = seed
	return NewSim(p, 50e-6, 200e-9).Run()
}
func violated(r *Res) bool { return r.S1+r.S2+r.S3Neg+r.S3Diff+r.Stuck > 0 }

func TestGates(t *testing.T) {
	seen := map[string]bool{}
	var mu sync.Mutex
	t.Run("all", func(t *testing.T) {
		for _, p := range gate(16) {
			p := p
			t.Run(p.Name, func(t *testing.T) {
				t.Parallel()
				for seed := uint64(1); seed <= 8; seed++ {
					r := run(p, seed)
					if p.Rules == full {
						if (violated(r) && r.BadDraws == 0) || r.Miss+r.OpenAtDraw > 0 {
							t.Errorf("seed %d: %+v", seed, r)
						}
						continue
					}
					mu.Lock()
					seen[p.Name] = seen[p.Name] || violated(r)
					mu.Unlock()
				}
			})
		}
	})
	for n, v := range seen {
		if !v {
			t.Errorf("%s: no violation in 8 runs", n)
		}
	}
}

func TestDrawBudget(t *testing.T) {
	for rho := 0; rho <= 3; rho++ {
		p := base()
		p.N, p.F, p.Attack, p.Rho, p.Dur = 16, 0, "redraw", rho, 100
		if r := run(p, 1); r.Draws != 1+rho {
			t.Errorf("rho %d: %d draws", rho, r.Draws)
		}
	}
}

func TestLeaderRotation(t *testing.T) {
	p := base()
	s := NewSim(p, 50e-6, 0)
	s.h0[0][1], s.h0[0][2] = 10, 25
	for i := int16(0); i < 3; i++ {
		if s.leader(0, s.h0[0][i], i, 1) != s.mem[0][i] || s.jleader(0, i, 1) != s.mem[0][i] {
			t.Errorf("instance %d", i)
		}
	}
}

func TestDeterministic(t *testing.T) {
	p := base()
	p.N, p.SwEvery, p.MigRate, p.EpochH = 16, 5, 3, 40
	a, b := run(p, 3), run(p, 3)
	if a.Events != b.Events || a.LocalOK != b.LocalOK || !a.Conserve || a.MigOK == 0 || a.Draws < 2 {
		t.Errorf("%+v", a)
	}
}

func TestStreams(t *testing.T) {
	type a struct {
		t0      float64
		a, b    int32
		amt     int64
		crossed bool
	}
	trace := func(p Params) (out []a, mem [][]int32) {
		p.Seed, p.N, p.Dur, p.Drain = 5, 16, 40, 20
		s := NewSim(p, 50e-6, 200e-9)
		mem = append(mem, s.mem...)
		s.Run()
		for _, x := range s.txs {
			if !x.mig {
				out = append(out, a{x.t0, x.a, x.b, x.amt, x.a/int32(p.Accts) != x.b/int32(p.Accts)})
			}
		}
		return
	}
	ps := append(cost(4, 0.10, []float64{60})[:2], cost(4, 0.10, []float64{60})[2:]...)
	for i := 0; i < len(ps); i += 2 {
		x, mx := trace(ps[i])
		y, my := trace(ps[i+1])
		if len(x) == 0 || len(x) != len(y) {
			t.Fatalf("%s: %d and %d arrivals", ps[i].Name, len(x), len(y))
		}
		if i+1 < len(ps) && ps[i].F == ps[i+1].F && !reflect.DeepEqual(mx, my) {
			t.Errorf("%s: committees differ", ps[i].Name)
		}
		for j := range x {
			if x[j] != y[j] {
				t.Fatalf("arrival %d differs: %v %v", j, x[j], y[j])
			}
		}
	}
	c := compose()
	x, _ := trace(c[0])
	for _, p := range c[1:] {
		if y, _ := trace(p); !reflect.DeepEqual(x, y) {
			t.Errorf("%s: arrivals differ from %s", p.Name, c[0].Name)
		}
	}
}

func TestCheckpoint(t *testing.T) {
	for _, c := range []int{0, 10} {
		p := base()
		p.Seed, p.N, p.F, p.SwEvery, p.Ckpt, p.Streams = 3, 16, 0, 5, c, true
		s := NewSim(p, 50e-6, 200e-9)
		r := s.Run()
		off := 0
		for sh := range s.h0 {
			for i, h := range s.h0[sh] {
				if i > 0 && (h-1)%10 != 0 {
					off++
				}
			}
		}
		if violated(r) || len(r.SwDelay) == 0 || (c == 10) != (off == 0) {
			t.Errorf("interval %d: %d switches, %d between checkpoints, %+v", c, len(r.SwDelay), off, r)
		}
	}
}

func TestGuard(t *testing.T) {
	for _, f := range []float64{0, 0.1} {
		p := base()
		p.Seed, p.N, p.F, p.ByzMode, p.SwEvery, p.EpochH, p.StateMB, p.Dur, p.Streams = 4, 16, f, "silent", 7, 40, 10, 90, true
		p.Guard = 2
		s := NewSim(p, 50e-6, 200e-9)
		r := s.Run()
		if violated(r) || (f == 0) != (r.Holds == 0) || f == 0 && (r.Falls > 0 || len(r.SwDelay) == 0) {
			t.Errorf("F=%g: %d holds, %d fallbacks, %d switches", f, r.Holds, r.Falls, len(r.SwDelay))
		}
		q := p
		q.Guard = 0
		if f == 0 {
			if x := NewSim(q, 50e-6, 200e-9).Run(); x.LocalOK != r.LocalOK || x.Events != r.Events {
				t.Errorf("the rule changed a run without faults: %d and %d events", x.Events, r.Events)
			}
		}
	}
	falls := map[string]int{}
	for _, p := range guardGate(16, 1) {
		for sd := uint64(1); sd <= 2; sd++ {
			r := run(p, sd)
			if violated(r) && r.BadDraws == 0 {
				t.Errorf("%s, seed %d: violation at %.1f", p.Name, sd, r.FirstViol)
			}
			falls[p.Name] += r.Falls
		}
	}
	n := 0
	for _, f := range falls {
		if f > 0 {
			n++
		}
	}
	t.Logf("fallbacks under attack: %v", falls)
	if n == 0 {
		t.Error("no gate exercises the fallback")
	}
}

func TestRota(t *testing.T) {
	p := base()
	p.Seed, p.N, p.F, p.ByzMode, p.EpochH, p.StateMB, p.Dur, p.Drain, p.Proto, p.Streams = 5, 16, 0, "silent", 40, 10, 60, 300, pJolt, true
	q := p
	q.Rota = true
	a, b := NewSim(p, 50e-6, 200e-9).Run(), NewSim(q, 50e-6, 200e-9).Run()
	if a.Events != b.Events || a.LocalOK != b.LocalOK {
		t.Errorf("the schedule changed a run without faults: %d and %d events", a.Events, b.Events)
	}
	for sd := uint64(1); sd <= 3; sd++ {
		h := q
		h.Seed, h.F, h.Guard, h.Attack = sd, 0.1, 1, "storm-switch"
		if r := NewSim(h, 50e-6, 200e-9).Run(); violated(r) || r.Stuck > 0 || r.PendL > 0 || r.PendX > 0 || r.Falls == 0 {
			t.Errorf("seed %d: violated %v, stuck %d, open %d and %d, fallbacks %d", sd, violated(r), r.Stuck, r.PendL, r.PendX, r.Falls)
		}
	}
	q.Slow, q.XTimeout, q.Drain, q.EpochH = 30, 120, 6000, 0
	if r := NewSim(q, 50e-6, 200e-9).Run(); violated(r) || r.LocalOK == 0 || r.PendL > 0 {
		t.Errorf("slow network: violated %v, %d committed, %d open", violated(r), r.LocalOK, r.PendL)
	}
}

func TestMeas(t *testing.T) {
	p := base()
	p.Seed, p.N, p.F, p.ByzMode, p.EpochH, p.StateMB, p.Dur, p.Drain, p.Proto, p.Streams, p.Rota, p.Guard = 5, 16, 0, "silent", 40, 10, 60, 600, pJolt, true, true, 1
	q := p
	q.Meas = true
	a, b := NewSim(p, 50e-6, 200e-9).Run(), NewSim(q, 50e-6, 200e-9).Run()
	if a.Events != b.Events || a.LocalOK != b.LocalOK {
		t.Errorf("measured delays changed a fast run without faults: %d and %d events", a.Events, b.Events)
	}
	q.Slow, q.XTimeout, q.Drain, q.EpochH = 20, 80, 3000, 0
	p.Slow, p.XTimeout, p.Drain, p.EpochH = 20, 80, 3000, 0
	a, b = NewSim(p, 50e-6, 200e-9).Run(), NewSim(q, 50e-6, 200e-9).Run()
	if a.Falls == 0 || b.Falls > 0 || violated(b) || b.PendL > 0 {
		t.Errorf("slow network without faults: %d fallbacks with fixed and %d with measured timeouts, violated %v, %d open", a.Falls, b.Falls, violated(b), b.PendL)
	}
	q.Slow, q.XTimeout, q.F = 10, 40, 0.1
	falls := 0
	for sd := uint64(1); sd <= 3; sd++ {
		q.Seed = sd
		r := NewSim(q, 50e-6, 200e-9).Run()
		falls += r.Falls
		if violated(r) || r.PendL > 0 || r.PendX > 0 || r.Stuck > 0 {
			t.Errorf("seed %d: violated %v, open %d and %d, stuck %d", sd, violated(r), r.PendL, r.PendX, r.Stuck)
		}
	}
	if falls == 0 {
		t.Error("no fallback with silent leaders on a slow network")
	}
}

func TestEvidence(t *testing.T) {
	s := &Sim{p: Params{Meas: true, N: 4}, blocks: []Block{{m: 0.1, round: 1}, {m: 0.1, round: 3, parent: 0}, {m: 2, round: 3, parent: 0}, {m: 0, round: 3, parent: 0}, {m: 1.2, round: -2, parent: 0}}}
	for i, want := range []int32{0, 1, 0, 0, 0} {
		if i > 0 && s.evidence(&s.blocks[i]) != want {
			t.Errorf("block %d: %d failed turns counted, want %d", i, s.evidence(&s.blocks[i]), want)
		}
	}
}
