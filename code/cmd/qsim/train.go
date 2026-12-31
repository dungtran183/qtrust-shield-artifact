package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sync"
)

type Env struct {
	tx    [][2]int32
	home  []int16
	per   int
	k     int
	v     *View
	r     int
	max   int
	fut   []map[int32][]int32
	cross []float64
	imb   []float64
}

func newEnv(prefix string, off, rounds, per, k, max int, ahead bool) *Env {
	tx, tail := loadTrace(prefix, off, rounds*per).local()
	e := &Env{tx: tx, per: per, k: k, max: max, v: newView(viewKeep), home: make([]int16, len(tail))}
	for i, t := range tail {
		e.home[i] = int16(t % uint32(k))
	}
	if ahead {
		for r := 0; r < rounds; r++ {
			m := map[int32][]int32{}
			for _, x := range tx[r*per : (r+1)*per] {
				m[x[0]] = append(m[x[0]], x[1])
				m[x[1]] = append(m[x[1]], x[0])
			}
			e.fut = append(e.fut, m)
		}
	}
	return e
}

func (e *Env) play(see func(a, b int32)) {
	c, load := 0, make([]float64, e.k)
	for _, x := range e.tx[e.r*e.per : (e.r+1)*e.per] {
		h, g := e.home[x[0]], e.home[x[1]]
		load[h]++
		if h != g {
			c++
			load[g]++
		}
		see(x[0], x[1])
	}
	m, all := 0.0, 0.0
	for _, l := range load {
		m, all = math.Max(m, l), all+l
	}
	e.cross = append(e.cross, float64(c)/float64(e.per))
	e.imb = append(e.imb, m*float64(e.k)/all)
	e.r++
}

const (
	horizon   = 10
	discount  = 0.9
	loadPrice = 0.3
	movePrice = 0.1
	thin      = 0.10
)

func (e *Env) gain(a int32, to, h int, load []float64, all float64) float64 {
	if to == h {
		return 0
	}
	g, n, d := 0.0, 0.0, 1.0
	for i := e.r; i < e.r+horizon && i < len(e.fut); i++ {
		for _, b := range e.fut[i][a] {
			switch int(e.home[b]) {
			case to:
				g += d
			case h:
				g -= d
			}
			n += d
		}
		d *= discount
	}
	g -= loadPrice * n * math.Max(0, load[to]-e.v.w[a]-load[h]) / (all / float64(e.k))
	return g/math.Sqrt(1+n) - movePrice
}

type sample struct {
	x    [][]float64
	v    []float64
	act  int
	logp float64
	r    float64
}

func critic(x [][]float64, sum []float64) []float64 {
	b := 0
	for j := range sum {
		if sum[j] > sum[b] {
			b = j
		}
	}
	return x[b]
}

func (e *Env) collect(n *Net, r *Rng, rounds int, sign float64) []sample {
	var out []sample
	idle := func(int32) bool { return false }
	sum := make([]float64, e.k)
	for t := 0; t+horizon < rounds; t++ {
		e.play(e.v.see)
		cur := append([]int16(nil), e.home...)
		load, all := e.v.loads(cur, e.k)
		first := len(out)
		var who []int32
		var from []int
		cand := e.v.candidates(e.home, idle)
		for _, a := range cand {
			e.v.sums(a, cur, sum)
			h := int(cur[a])
			s := sample{x: make([][]float64, e.k)}
			p := make([]float64, e.k)
			for j := range p {
				s.x[j] = make([]float64, nFeat)
				e.v.features(s.x[j], a, j, h, e.k, sum, load, all)
				p[j] = n.score(s.x[j])
			}
			softmax(p)
			u := r.f()
			for s.act = 0; s.act < e.k-1 && u >= p[s.act]; s.act++ {
				u -= p[s.act]
			}
			if r.f() < thin {
				s.logp, s.v = math.Log(p[s.act]+1e-12), critic(s.x, sum)
				out = append(out, s)
				who, from = append(who, a), append(from, h)
			}
			e.v.shift(a, cur, load, s.act)
		}
		ms, key := e.v.moves(cand, e.home, cur, sum)
		for _, m := range top(ms, e.max, func(i int) float64 { return sign * key[i] }) {
			e.home[m.a] = m.to
			e.v.asked[m.a] = e.v.n
		}
		for i, a := range who {
			s := &out[first+i]
			s.r = sign * e.gain(a, s.act, from[i], load, all)
		}
		e.v.decay()
	}
	return out
}

type trainCfg struct {
	prefix        string
	lo, hi        int
	per, k, max   int
	rounds, iters int
	envs          int
	seed          uint64
	sign          float64
}

func train(c trainCfg, out string) {
	r := Rng(c.seed*7919 + 11)
	pi, vf := newNet(&r, nFeat, 32, 32, 1), newNet(&r, nFeat, 32, 32, 1)
	op, ov := &Adam{lr: 2e-3}, &Adam{lr: 2e-3}
	for it := 0; it < c.iters; it++ {
		parts := make([][]sample, c.envs)
		var wg sync.WaitGroup
		for i := range parts {
			off := c.lo + r.n(c.hi-c.lo-c.rounds*c.per)
			q := Rng(r.u())
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				parts[i] = newEnv(c.prefix, off, c.rounds, c.per, c.k, c.max, true).collect(pi, &q, c.rounds, c.sign)
			}(i)
		}
		wg.Wait()
		var all []sample
		mr := 0.0
		for _, p := range parts {
			all = append(all, p...)
		}
		adv := make([]float64, len(all))
		m, s := 0.0, 0.0
		for i := range all {
			mr += all[i].r
			adv[i] = all[i].r - vf.score(all[i].v)
			m += adv[i]
		}
		m /= float64(len(all))
		for i := range adv {
			s += (adv[i] - m) * (adv[i] - m)
		}
		s = math.Sqrt(s/float64(len(all))) + 1e-8
		for ep := 0; ep < 3; ep++ {
			ord := make([]int, len(all))
			for i := range ord {
				ord[i] = i
			}
			for i := len(ord) - 1; i > 0; i-- {
				j := r.n(i + 1)
				ord[i], ord[j] = ord[j], ord[i]
			}
			for b := 0; b < len(ord); b += 4096 {
				e := b + 4096
				if e > len(ord) {
					e = len(ord)
				}
				gp, gv := grads(pi, vf, all, adv, m, s, ord[b:e])
				op.step(pi, gp, 1/float64(e-b))
				ov.step(vf, gv, 1/float64(e-b))
			}
		}
		if it%10 == 9 {
			fmt.Printf("iteration %d decisions %d mean reward %.3f\n", it+1, len(all), mr/float64(len(all)))
			b, _ := json.Marshal(pi)
			if err := os.WriteFile(out, b, 0o644); err != nil {
				panic(err)
			}
		}
	}
}

func grads(pi, vf *Net, all []sample, adv []float64, m, s float64, idx []int) ([][]float64, [][]float64) {
	const parts = 8
	gp, gv := make([][][]float64, parts), make([][][]float64, parts)
	var wg sync.WaitGroup
	for w := 0; w < parts; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			gp[w], gv[w] = pi.zero(), vf.zero()
			var act [][][]float64
			var fv [][]float64
			for q := w; q < len(idx); q += parts {
				i := idx[q]
				d := &all[i]
				k := len(d.x)
				p := make([]float64, k)
				if act == nil {
					act = make([][][]float64, k)
				}
				for j := range p {
					act[j] = pi.forward(d.x[j], act[j])
					p[j] = act[j][len(act[j])-1][0]
				}
				softmax(p)
				a := (adv[i] - m) / s
				ratio := math.Exp(math.Log(p[d.act]+1e-12) - d.logp)
				g := -a * ratio
				if a > 0 && ratio > 1.2 || a < 0 && ratio < 0.8 {
					g = 0
				}
				h := 0.0
				for _, x := range p {
					h -= x * math.Log(x+1e-12)
				}
				for j := range p {
					one := 0.0
					if j == d.act {
						one = 1
					}
					pi.back(act[j], g*(one-p[j])+0.002*p[j]*(math.Log(p[j]+1e-12)+h), gp[w])
				}
				fv = vf.forward(d.v, fv)
				f := fv
				vf.back(f, f[len(f)-1][0]-d.r, gv[w])
			}
		}(w)
	}
	wg.Wait()
	for w := 1; w < parts; w++ {
		for l := range gp[0] {
			for i := range gp[0][l] {
				gp[0][l][i] += gp[w][l][i]
				gv[0][l][i] += gv[w][l][i]
			}
		}
	}
	return gp[0], gv[0]
}

func quick(p Params, off, rounds, per int) (float64, float64) {
	e := newEnv(p.Trace, off, rounds, per, p.K, p.MigMax, false)
	pol := newPolicy(&p)
	see := func(a, b int32) {}
	if pol != nil {
		see = pol.see
	}
	free := func(int32) bool { return false }
	for t := 0; t < rounds; t++ {
		e.play(see)
		if pol != nil {
			for _, m := range pol.round(e.home, p.K, p.MigMax, free) {
				e.home[m.a] = m.to
			}
		}
	}
	return mean(e.cross), mean(e.imb)
}
