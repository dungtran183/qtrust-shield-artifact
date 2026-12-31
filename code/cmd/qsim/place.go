package main

import (
	"encoding/binary"
	"io"
	"math"
	"os"
	"sort"
)

type Trace struct {
	tx  [][2]uint32
	acc []uint32
}

func loadTrace(prefix string, off, n int) *Trace {
	f, err := os.Open(prefix + ".tx")
	if err != nil {
		panic(err)
	}
	defer f.Close()
	b := make([]byte, 8*n)
	if _, err := f.ReadAt(b, int64(off)*8); err != nil && err != io.EOF {
		panic(err)
	} else if err == io.EOF {
		panic("the window ends after the trace")
	}
	t := &Trace{tx: make([][2]uint32, n)}
	for i := range t.tx {
		t.tx[i] = [2]uint32{binary.LittleEndian.Uint32(b[8*i:]), binary.LittleEndian.Uint32(b[8*i+4:])}
	}
	t.acc = loadAcc(prefix)
	return t
}

func loadAcc(prefix string) []uint32 {
	b, err := os.ReadFile(prefix + ".acc")
	if err != nil {
		panic(err)
	}
	a := make([]uint32, len(b)/4)
	for i := range a {
		a[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return a
}

func (t *Trace) local() (tx [][2]int32, tail []uint32) {
	ids := map[uint32]int32{}
	id := func(a uint32) int32 {
		n, ok := ids[a]
		if !ok {
			n = int32(len(tail))
			ids[a] = n
			tail = append(tail, t.acc[a])
		}
		return n
	}
	for _, x := range t.tx {
		tx = append(tx, [2]int32{id(x[0]), id(x[1])})
	}
	return
}

func traceLen(prefix string) int {
	i, err := os.Stat(prefix + ".tx")
	if err != nil {
		panic(err)
	}
	return int(i.Size() / 8)
}

func (p *Params) window() (int, int) {
	hi := p.TrHi
	if hi == 0 {
		hi = traceLen(p.Trace)
	}
	n := int(p.Rate*float64(p.K)*p.Dur*1.05) + 1000
	step := (hi - p.TrLo) / p.Wins
	if step < n || p.WinOff+n > step {
		panic("the windows overlap")
	}
	return p.TrLo + p.WinOff + (int(p.Seed)-p.Win0)%p.Wins*step, n
}

type Move struct {
	a  int32
	to int16
}

type Policy interface {
	see(a, b int32)
	round(home []int16, k, max int, busy func(int32) bool) []Move
}

type View struct {
	keep  float64
	nb    map[int32]map[int32]float64
	w     map[int32]float64
	now   map[int32]float64
	asked map[int32]int
	n     int
}

func newView(keep float64) *View {
	return &View{keep: keep, nb: map[int32]map[int32]float64{}, w: map[int32]float64{}, now: map[int32]float64{}, asked: map[int32]int{}}
}

func (v *View) see(a, b int32) {
	for _, x := range [][2]int32{{a, b}, {b, a}} {
		m := v.nb[x[0]]
		if m == nil {
			m = map[int32]float64{}
			v.nb[x[0]] = m
		}
		m[x[1]]++
		v.w[x[0]]++
		v.now[x[0]]++
	}
}

func (v *View) decay() {
	v.n++
	v.now = map[int32]float64{}
	for a, m := range v.nb {
		w := 0.0
		ks := make([]int32, 0, len(m))
		for b := range m {
			ks = append(ks, b)
		}
		sort.Slice(ks, func(i, j int) bool { return ks[i] < ks[j] })
		for _, b := range ks {
			x := m[b] * v.keep
			if x < 0.05 {
				delete(m, b)
				continue
			}
			m[b] = x
			w += x
		}
		if len(m) == 0 {
			delete(v.nb, a)
			delete(v.w, a)
			continue
		}
		v.w[a] = w
	}
}

func (v *View) ids() []int32 {
	x := make([]int32, 0, len(v.w))
	for a := range v.w {
		x = append(x, a)
	}
	sort.Slice(x, func(i, j int) bool { return x[i] < x[j] })
	return x
}

type Clpa struct {
	e     [][2]int32
	hist  [][][2]int32
	hold  int
	r     Rng
	beta  float64
	iters int
}

func (c *Clpa) see(a, b int32) { c.e = append(c.e, [2]int32{a, b}) }

func (c *Clpa) round(home []int16, k, max int, busy func(int32) bool) []Move {
	c.hist = append(c.hist, c.e)
	c.e = nil
	if len(c.hist) > c.hold {
		c.hist = c.hist[1:]
	}
	idx := map[int32]int{}
	var id []int32
	var adj [][]int32
	at := func(a int32) int {
		i, ok := idx[a]
		if !ok {
			i = len(id)
			idx[a] = i
			id = append(id, a)
			adj = append(adj, nil)
		}
		return i
	}
	for _, h := range c.hist {
		for _, x := range h {
			if home[x[0]] < 0 || home[x[1]] < 0 {
				continue
			}
			i, j := at(x[0]), at(x[1])
			adj[i], adj[j] = append(adj[i], int32(j)), append(adj[j], int32(i))
		}
	}
	n := len(id)
	if n == 0 {
		return nil
	}
	part, num := make([]int, n), make([]int, k)
	for i, a := range id {
		part[i] = int(home[a])
		num[part[i]]++
	}
	cross, inner := make([]int, k), make([]int, k)
	for i := range adj {
		for _, j := range adj[i] {
			if part[i] != part[j] {
				cross[part[j]]++
			} else {
				inner[part[j]]++
			}
		}
	}
	load := make([]int, k)
	least := func() float64 {
		m := math.MaxInt64
		for _, x := range load {
			if x < m {
				m = x
			}
		}
		return float64(m)
	}
	for s := range load {
		load[s] = cross[s] + inner[s]/2
	}
	min := least()
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j := c.r.n(i + 1)
		order[i], order[j] = order[j], order[i]
	}
	upd := make([]int, n)
	cnt, done := make([]int, k), make([]bool, k)
	for it := 0; it < c.iters; it++ {
		moved := false
		for _, v := range order {
			if upd[v] >= 50 {
				continue
			}
			for s := range cnt {
				cnt[s], done[s] = 0, false
			}
			for _, u := range adj[v] {
				cnt[part[u]]++
			}
			best, to := -9999.0, part[v]
			for _, u := range adj[v] {
				s := part[u]
				if done[s] {
					continue
				}
				done[s] = true
				if x := float64(cnt[s]) / float64(len(adj[v])) * (1 - c.beta*float64(load[s])/min); x > best {
					best, to = x, s
				}
			}
			old := part[v]
			if to == old || num[old] <= 1 {
				continue
			}
			moved = true
			part[v] = to
			upd[v]++
			num[old]--
			num[to]++
			for _, u := range adj[v] {
				switch s := part[u]; {
				case s != to && s != old:
					load[to]++
					load[old]--
				case s == to:
					load[old]--
				default:
					load[to]++
				}
			}
			min = least()
		}
		if !moved {
			break
		}
	}
	var ms []Move
	var w []int
	for i, a := range id {
		if part[i] != int(home[a]) && !busy(a) {
			ms = append(ms, Move{a, int16(part[i])})
			w = append(w, len(adj[i]))
		}
	}
	return top(ms, max, func(i int) float64 { return float64(w[i]) })
}

func top(ms []Move, max int, key func(int) float64) []Move {
	o := make([]int, len(ms))
	k := make([]float64, len(ms))
	for i := range o {
		o[i], k[i] = i, key(i)
	}
	sort.Slice(o, func(i, j int) bool {
		if k[o[i]] != k[o[j]] {
			return k[o[i]] > k[o[j]]
		}
		return ms[o[i]].a < ms[o[j]].a
	})
	if len(o) > max {
		o = o[:max]
	}
	r := make([]Move, len(o))
	for i, x := range o {
		r[i] = ms[x]
	}
	return r
}

type Learned struct {
	v    *View
	net  *Net
	sign float64
}

const nFeat = 10

func (v *View) features(x []float64, a int32, j, h, k int, sum, load []float64, all float64) {
	w := v.w[a]
	mean := all/float64(k) + 1e-9
	x[0] = sum[j] / w
	x[1] = 0
	if j == h {
		x[1] = 1
	}
	x[2] = sum[h] / w
	x[3] = math.Log1p(w) / 5
	x[4] = math.Log1p(sum[j]) / 5
	x[5] = math.Min(load[j]/mean-1, 3)
	x[6] = math.Min(load[h]/mean-1, 3)
	x[7] = math.Min(w/mean, 3)
	x[8] = math.Min(v.now[a]/w, 1)
	x[9] = 1
	if n, ok := v.asked[a]; ok {
		x[9] = math.Min(float64(v.n-n), 5) / 5
	}
}

func (v *View) candidates(home []int16, busy func(int32) bool) []int32 {
	var ms []Move
	for _, a := range v.ids() {
		if v.w[a] >= 1.5 && home[a] >= 0 && !busy(a) {
			ms = append(ms, Move{a: a})
		}
	}
	ms = top(ms, 2000, func(i int) float64 { return v.w[ms[i].a] })
	r := make([]int32, len(ms))
	for i := range ms {
		r[i] = ms[i].a
	}
	return r
}

func (v *View) loads(home []int16, k int) (load []float64, all float64) {
	load = make([]float64, k)
	for _, a := range v.ids() {
		if h := home[a]; h >= 0 {
			load[h] += v.w[a]
			all += v.w[a]
		}
	}
	return
}

func (v *View) sums(a int32, home []int16, sum []float64) {
	for j := range sum {
		sum[j] = 0
	}
	m := v.nb[a]
	ks := make([]int32, 0, len(m))
	for b := range m {
		ks = append(ks, b)
	}
	sort.Slice(ks, func(i, j int) bool { return ks[i] < ks[j] })
	for _, b := range ks {
		if h := home[b]; h >= 0 {
			sum[h] += m[b]
		}
	}
}

func (l *Learned) see(a, b int32) { l.v.see(a, b) }

func (l *Learned) round(home []int16, k, max int, busy func(int32) bool) []Move {
	v := l.v
	cur := append([]int16(nil), home...)
	load, all := v.loads(cur, k)
	sum, p := make([]float64, k), make([]float64, k)
	x := make([]float64, nFeat)
	var buf [][]float64
	cand := v.candidates(home, busy)
	for sw := 0; sw < sweeps; sw++ {
		for _, a := range cand {
			v.sums(a, cur, sum)
			h := int(cur[a])
			for j := range p {
				v.features(x, a, j, h, k, sum, load, all)
				buf = l.net.forward(x, buf)
				p[j] = buf[len(buf)-1][0]
			}
			best := h
			for j := range p {
				if p[j] > p[best] {
					best = j
				}
			}
			v.shift(a, cur, load, best)
		}
	}
	ms, key := v.moves(cand, home, cur, sum)
	ms = top(ms, max, func(i int) float64 { return l.sign * key[i] })
	for _, m := range ms {
		v.asked[m.a] = v.n
	}
	v.decay()
	return ms
}

func (v *View) shift(a int32, cur []int16, load []float64, to int) {
	load[cur[a]] -= v.w[a]
	load[to] += v.w[a]
	cur[a] = int16(to)
}

func (v *View) moves(cand []int32, home, cur []int16, sum []float64) (ms []Move, key []float64) {
	for _, a := range cand {
		if cur[a] != home[a] {
			v.sums(a, cur, sum)
			ms = append(ms, Move{a, cur[a]})
			key = append(key, sum[cur[a]]-sum[home[a]])
		}
	}
	return
}

func softmax(p []float64) {
	m, s := math.Inf(-1), 0.0
	for _, x := range p {
		m = math.Max(m, x)
	}
	for i := range p {
		p[i] = math.Exp(p[i] - m)
		s += p[i]
	}
	for i := range p {
		p[i] /= s
	}
}

func newPolicy(p *Params) Policy {
	switch p.Policy {
	case "", "idle":
		return nil
	case "clpa":
		return &Clpa{hold: clpaHold, r: Rng(p.Seed*104729 + 5), beta: 0.5, iters: 100}
	}
	l := &Learned{v: newView(viewKeep), net: loadNet(p.Net), sign: 1}
	if p.Policy == "poisoned" {
		l.sign = -1
	}
	return l
}

var (
	clpaHold = 1
	viewKeep = 0.9
	sweeps   = 3
)

func (s *Sim) loadWindow() {
	off, n := s.p.window()
	s.ttx, s.tail = loadTrace(s.p.Trace, off, n).local()
	s.pol = newPolicy(&s.p)
	cnt := make([]int, len(s.tail))
	for _, x := range s.ttx {
		cnt[x[0]]++
		cnt[x[1]]++
	}
	o := make([]int, len(cnt))
	for i := range o {
		o[i] = i
	}
	sort.SliceStable(o, func(i, j int) bool { return cnt[o[i]] > cnt[o[j]] })
	s.hot = make([]bool, len(cnt))
	for _, a := range o[:100] {
		s.hot[a] = true
	}
}

func (s *Sim) place() {
	busy := func(a int32) bool { return s.home[a] < 0 || s.frozen[a] >= 0 || s.drain[a] >= 0 }
	for _, m := range s.pol.round(s.home, s.p.K, s.p.MigMax, busy) {
		h := s.home[m.a]
		if h == m.to || h < 0 {
			continue
		}
		s.res.MigAsked++
		if s.p.Ideal {
			s.home[m.a], s.route[m.a] = m.to, m.to
			s.res.MigOK++
			continue
		}
		d := int(m.to)
		if d > int(h) {
			d--
		}
		s.migq[h] = append(s.migq[h], s.newMigTo(int32(h), m.a, d))
	}
}

func meanAll(a, b []float64) float64 {
	s := 0.0
	for _, x := range a {
		s += x
	}
	for _, x := range b {
		s += x
	}
	return s / math.Max(1, float64(len(a)+len(b)))
}
