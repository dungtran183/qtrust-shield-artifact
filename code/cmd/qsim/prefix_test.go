package main

import (
	"testing"
)

func TestConservationInEveryPrefix(t *testing.T) {
	p := base()
	p.N, p.SwEvery, p.MigRate, p.EpochH, p.Dur, p.Drain, p.Seed = 16, 5, 3, 40, 70, 0, 3
	end := p.Dur + 60
	s := NewSim(p, 50e-6, 200e-9)
	first := map[int32]int{}
	low, high := 0, 0
	for now := 0.005; now < end; now += 0.005 {
		s.p.Drain = now - s.p.Dur
		s.at(now+1e-9, Msg{kind: mTimer, to: 0, h: -1})
		if r := s.Run(); !r.Conserve || violated(r) {
			t.Fatalf("at %.3f s: %+v", now, r)
		}
		var sum int64
		for _, b := range s.bal {
			sum += b
		}
		if sum < s.total {
			low++
		} else if sum > s.total {
			high++
		}
		for i := range s.txs {
			if x := &s.txs[i]; x.crossed && !x.mig && first[int32(i)] == 0 {
				if x.apS == dCommit && x.apD == dNone {
					first[int32(i)] = 1
				} else if x.apD == dCommit && x.apS == dNone {
					first[int32(i)] = 2
				}
			}
		}
	}
	n := [3]int{}
	for _, d := range first {
		n[d]++
	}
	if n[1] == 0 || n[2] == 0 || low == 0 || high == 0 {
		t.Errorf("both orders must occur: debit first %d, credit first %d; sum below %d, above %d times", n[1], n[2], low, high)
	}
	t.Logf("debit first %d, credit first %d; sum below %d, above %d times; %d draws, %d migrations", n[1], n[2], low, high, s.res.Draws, s.res.MigOK)
	for i := range s.txs {
		if x := &s.txs[i]; x.crossed && !x.mig && (x.apS == dCommit) != (x.apD == dCommit) {
			t.Error("a transfer is settled on one side only at the end")
		}
	}
}
