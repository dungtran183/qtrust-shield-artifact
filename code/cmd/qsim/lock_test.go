package main

import "testing"

func TestLockedMigration(t *testing.T) {
	try := func(f func(s *Sim, a, m int32)) (moved, refused bool) {
		p := base()
		p.N, p.Rules.Drain, p.Streams = 16, true, true
		s := NewSim(p, 50e-6, 0)
		s.now = 1
		a := int32(3)
		m := s.newMigTo(0, a, 0)
		s.txs = append(s.txs, Tx{a: a, b: 7, src: 0, dst: 1, crossed: true}, Tx{a: 8, b: a, src: 1, dst: 0, crossed: true})
		v := int32(len(s.txs) - 2)
		s.migq[0], s.drain[a] = []int32{m}, m
		f(s, a, m)
		b := Block{ops: []Op{{opVoteDst, 0, v + 1}}}
		s.migrations(0, &b, map[Op]bool{{opVoteSrc, 0, v}: true}, false, false)
		return b.ops[len(b.ops)-1] == Op{opMig, 0, m}, len(s.migq[0]) == 0
	}
	for _, c := range []struct {
		name           string
		moved, refused bool
		f              func(s *Sim, a, m int32)
	}{
		{"votes after the lock", true, false, func(s *Sim, a, m int32) {}},
		{"votes after the lock, strict", false, false, func(s *Sim, a, m int32) { s.p.Rules.LockStrict = true }},
		{"open reference", false, false, func(s *Sim, a, m int32) { s.refs[a] = 1 }},
		{"reservation", false, false, func(s *Sim, a, m int32) { s.held[a] = 5 }},
		{"frozen", false, true, func(s *Sim, a, m int32) { s.frozen[a] = 99 }},
		{"boundary pending", false, true, func(s *Sim, a, m int32) { s.pend[0] = true }},
		{"locked for another migration", false, true, func(s *Sim, a, m int32) { s.drain[a] = s.newMigTo(0, a, 1) }},
		{"not locked", false, false, func(s *Sim, a, m int32) { s.drain[a] = -1 }},
	} {
		if m, r := try(c.f); m != c.moved || r != c.refused {
			t.Errorf("%s: moved %v, refused %v", c.name, m, r)
		}
	}
}

func TestLockEnds(t *testing.T) {
	pre := synthetic(t, 60000)
	run := func(strict bool) *Res {
		p := base()
		p.N, p.Proto, p.Dur, p.Drain, p.Rate, p.EpochH, p.Batch = 16, pJolt, 150, 900, 60, 100, 1000
		p.ByzMode, p.Streams, p.F, p.Guard, p.Rota, p.Meas = "silent", true, 0, 1, true, true
		p.Trace, p.Wins, p.Win0, p.Seed, p.Every, p.MigMax, p.Policy = pre, 1, 5, 5, 15, 40, "clpa"
		p.Rules.Drain, p.Rules.LockStrict, p.Retry = true, strict, 5
		return NewSim(p, 38.6e-6, 117e-9).Run()
	}
	c := make(chan *Res)
	go func() { c <- run(true) }()
	x, y := run(false), <-c
	mx := func(r *Res) float64 { return pct(append([]float64(nil), r.Unavail...), 1) }
	t.Logf("longest %.1f s against %.1f s, mean %.2f against %.2f", mx(x), mx(y), mean(x.Unavail), mean(y.Unavail))
	if x.Miss+y.Miss > 0 || violated(x) || !x.Conserve || x.MigOpen+x.PendX+x.PendL+x.Undecided > 0 {
		t.Errorf("unsafe or unfinished: miss %d", x.Miss)
	}
	if mean(x.Unavail) > mean(y.Unavail) {
		t.Error("accounts are locked longer than before")
	}
}
