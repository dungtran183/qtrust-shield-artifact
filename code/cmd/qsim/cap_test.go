package main

import "testing"

func TestLimit(t *testing.T) {
	s := &Sim{p: Params{Batch: 400, CapMu: true}}
	for _, c := range []struct {
		round int32
		m     float64
		want  int
	}{{-1, 0, 400}, {-1, 0.1, 400}, {3, 0.1, 400}, {-1, 2, 4960}, {3, 2, 4200}, {-1, 3600, 5000}, {3, 3600, 5000}} {
		if got := s.limit(&Block{round: c.round, m: c.m}); got < c.want-1 || got > c.want {
			t.Errorf("round %d, delay %g: %d, want %d", c.round, c.m, got, c.want)
		}
	}
	s.p.CapMu = false
	if s.limit(&Block{m: 2}) != 400 {
		t.Error("the limit moved without the option")
	}
}

func TestLimitInRun(t *testing.T) {
	p := measBase(20, 0.10)
	p.N, p.Dur, p.Drain, p.Seed, p.Guard, p.Rota, p.Meas, p.CapMu = 16, 120, 900, 3, 1, true, true, true
	p.Rate = 120
	s := NewSim(p, 38.6e-6, 117e-9)
	r := s.Run()
	if r.S1+r.S2+r.S3Neg+r.S3Diff > 0 || !r.Conserve {
		t.Fatal("violation")
	}
	big := 0
	for i := range s.blocks {
		n := len(s.blocks[i].ops)
		if n > s.limit(&s.blocks[i]) {
			t.Fatalf("block %d holds %d operations", i, n)
		}
		if n > 400 {
			big++
		}
	}
	if big == 0 {
		t.Fatal("no block above 400 operations")
	}
	t.Logf("%d blocks above 400 operations", big)
}
