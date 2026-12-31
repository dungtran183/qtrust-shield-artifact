package main

import (
	"math"
	"testing"
)

func TestCommitTimeout(t *testing.T) {
	for _, rota := range []bool{false, true} {
		p := base()
		p.N = 16
		if rota {
			p.XPer = 4
		}
		s := NewSim(p, 50e-6, 0)
		s.txs = append(s.txs, Tx{a: 1, b: 2, src: 0, dst: 1, crossed: true})
		tx := int32(len(s.txs) - 1)
		s.inst(tx)
		for v, e := range map[int16]float64{1: 0, 2: 1, 5: 4, 32: 31, 33: 32} {
			if rota {
				e = float64((v - 1) / 4)
			}
			s.q = nil
			s.xTimer(10, tx, 0, v)
			if got, want := s.q[0].t, 10+4*math.Pow(2, e); math.Abs(got-want) > 1e-9*want {
				t.Errorf("rota %v view %d: timer at %v, want %v", rota, v, got, want)
			}
		}
	}
}

func TestCommitCatchUp(t *testing.T) {
	for _, c := range []struct {
		rota     bool
		at, want int16
	}{{true, 1, 3}, {true, 3, 3}, {true, 4, 4}, {false, 1, 1}} {
		p := base()
		p.N = 16
		if c.rota {
			p.XPer = 4
		}
		s := NewSim(p, 50e-6, 0)
		s.txs = append(s.txs, Tx{a: 1, b: 2, src: 0, dst: 1, crossed: true})
		tx := int32(len(s.txs) - 1)
		in := s.inst(tx)
		in.mem[5] = XMem{on: true, v: c.at, lockV: 1, lockD: dCommit}
		s.xMsg(1, &s.vals[in.ids[5]], Msg{kind: xStart, tx: tx, v: 3, h: 5})
		if m := in.mem[5]; m.v != c.want || m.lockV != 1 || m.lockD != dCommit {
			t.Errorf("rota %v: from view %d to %d, want %d; lock %d %d", c.rota, c.at, m.v, c.want, m.lockV, m.lockD)
		}
	}
}

func TestPatientTimersInRun(t *testing.T) {
	p := base()
	p.N, p.K, p.F, p.ByzMode, p.EpochH, p.Dur, p.Drain, p.Streams = 16, 4, 0.12, "silent", 40, 90, 600, true
	p.Guard, p.Rota, p.Meas, p.XPer, p.VPer = 1, true, true, 4, 4
	for p.Seed = 1; p.Seed <= 3; p.Seed++ {
		r := NewSim(p, 50e-6, 0).Run()
		if r.BadDraws > 0 {
			continue
		}
		if r.S1+r.S2+r.S3Neg+r.S3Diff+r.Undecided+r.Stuck > 0 {
			t.Errorf("seed %d: %+v", p.Seed, r)
		}
	}
}
