package main

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func synthetic(t *testing.T, n int) string {
	pre := filepath.Join(t.TempDir(), "t")
	r := Rng(5)
	tx, acc := []byte{}, []byte{}
	for i := 0; i < 4000; i++ {
		acc = binary.LittleEndian.AppendUint32(acc, uint32(r.u()))
	}
	for i := 0; i < n; i++ {
		g := r.n(8)
		a, b := g*500+r.n(40), g*500+r.n(40)
		if r.f() < 0.1 {
			b = 7
		}
		if a == b {
			b = (b + 1) % 4000
		}
		tx = binary.LittleEndian.AppendUint32(tx, uint32(a))
		tx = binary.LittleEndian.AppendUint32(tx, uint32(b))
	}
	if os.WriteFile(pre+".tx", tx, 0o644) != nil || os.WriteFile(pre+".acc", acc, 0o644) != nil {
		t.Fatal("write")
	}
	return pre
}

func TestNetGradient(t *testing.T) {
	r := Rng(3)
	n := newNet(&r, 4, 6, 5, 1)
	x := []float64{0.3, -0.7, 1.1, 0.2}
	g := n.zero()
	n.back(n.forward(x), 2, g)
	for l := range n.W {
		for i := range n.W[l] {
			w := n.W[l][i]
			n.W[l][i] = w + 1e-5
			u := n.score(x)
			n.W[l][i] = w - 1e-5
			d := (u - n.score(x)) / 2e-5 * 2
			n.W[l][i] = w
			if math.Abs(d-g[l][i]) > 1e-6 {
				t.Fatalf("layer %d weight %d: %g, want %g", l, i, g[l][i], d)
			}
		}
	}
}

func TestPlacement(t *testing.T) {
	pre := synthetic(t, 60000)
	r := Rng(12)
	b, _ := json.Marshal(newNet(&r, nFeat, 32, 32, 1))
	net := filepath.Join(filepath.Dir(pre), "n.json")
	if err := os.WriteFile(net, b, 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(pol string, ideal, drain, r5 bool, retry int) Res {
		p := base()
		p.N, p.Proto, p.Dur, p.Drain, p.Rate, p.EpochH, p.Batch = 16, pJolt, 150, 900, 60, 100, 1000
		p.ByzMode, p.Streams, p.F, p.Guard, p.Rota, p.Meas = "silent", true, 0.10, 1, true, true
		p.Trace, p.Wins, p.Win0, p.Seed, p.Every, p.MigMax, p.Policy, p.Net = pre, 1, 5, 5, 15, 40, pol, net
		p.Ideal, p.Rules.Drain, p.Rules.R5, p.Retry = ideal, drain, r5, retry
		s := NewSim(p, 38.6e-6, 117e-9)
		return *s.Run()
	}
	idle := run("idle", false, true, true, 0)
	share := func(r Res) float64 { return float64(r.OffX) / float64(r.Offered) }
	cases := []struct {
		pol          string
		ideal, drain bool
	}{{"clpa", true, false}, {"clpa", false, true}, {"clpa", false, false}, {"random-net", false, true}}
	res2 := make(chan Res, 1)
	go func() { res2 <- run("clpa", false, true, true, 5) }()
	res := make([]chan Res, len(cases))
	for i, c := range cases {
		res[i] = make(chan Res, 1)
		go func(i int, pol string, ideal, drain bool) { res[i] <- run(pol, ideal, drain, true, 0) }(i, c.pol, c.ideal, c.drain)
	}
	for i, c := range cases {
		x := <-res[i]
		t.Logf("%+v: cross %.3f against %.3f, asked %d, done %d, refused %d", c, share(x), share(idle), x.MigAsked, x.MigOK, x.MigRef)
		if x.S1+x.S2+x.S3Neg+x.S3Diff > 0 || !x.Conserve || x.PendL+x.PendX+x.MigOpen+x.Undecided+x.Stuck > 0 {
			t.Errorf("%+v: unsafe or unfinished: %+v", c, x.PendX)
		}
		if x.MigAsked == 0 {
			t.Errorf("%+v: no request", c)
		}
		if x.Offered != idle.Offered {
			t.Errorf("%+v: other arrivals", c)
		}
		if c.pol == "clpa" && (c.ideal || c.drain) && share(x) > share(idle)-0.1 {
			t.Errorf("%+v: no gain", c)
		}
	}
	if x := run("clpa", false, false, false, 0); x.S3Neg+x.S3Diff == 0 {
		t.Error("without R5 the requests broke nothing, so the test shows nothing")
	}
	x, y := <-res2, run("clpa", false, true, true, 0)
	ok := func(r Res) int { return r.LocalOK + r.CrossC }
	t.Logf("committed %d of %d, with resubmission %d (%d submitted again)", ok(y), y.Offered, ok(x), x.Again)
	if x.Again == 0 || ok(x) <= ok(y) || ok(x) > x.Offered || x.Offered != y.Offered {
		t.Error("resubmission does not bring aborted transfers back, or counts them twice")
	}
	if x.S1+x.S2+x.S3Neg+x.S3Diff > 0 || !x.Conserve || x.PendL+x.PendX+x.MigOpen+x.Undecided+x.Stuck > 0 {
		t.Error("unsafe or unfinished with resubmission")
	}
}

func TestViewOrder(t *testing.T) {
	build := func() *View {
		v, r := newView(0.9), Rng(3)
		for i := 0; i < 30; i++ {
			for j := 0; j < 400; j++ {
				v.see(int32(r.n(20)), int32(20+r.n(60)))
			}
			v.decay()
		}
		return v
	}
	a := build()
	for i := 0; i < 20; i++ {
		b := build()
		for x, w := range a.w {
			if b.w[x] != w {
				t.Fatalf("account %d has weight %v and then %v", x, w, b.w[x])
			}
		}
	}
}
