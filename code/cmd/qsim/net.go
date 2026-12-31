package main

import (
	"encoding/json"
	"math"
	"os"
)

type Net struct {
	N []int       `json:"n"`
	W [][]float64 `json:"w"`
}

func newNet(r *Rng, n ...int) *Net {
	t := &Net{N: n}
	for l := 0; l+1 < len(n); l++ {
		w := make([]float64, n[l+1]*(n[l]+1))
		sc := 1 / math.Sqrt(float64(n[l]))
		if l+2 == len(n) {
			sc *= 0.1
		}
		for i := range w {
			if i%(n[l]+1) != n[l] {
				w[i] = sc * r.norm()
			}
		}
		t.W = append(t.W, w)
	}
	return t
}

func (t *Net) forward(x []float64, buf ...[][]float64) [][]float64 {
	var a [][]float64
	if len(buf) > 0 && buf[0] != nil {
		a = buf[0]
	} else {
		for _, n := range t.N {
			a = append(a, make([]float64, n))
		}
	}
	copy(a[0], x)
	for l, w := range t.W {
		in, y := a[l], a[l+1]
		for i := range y {
			o := i * (t.N[l] + 1)
			r := w[o : o+len(in)+1]
			s := r[len(in)]
			for j, v := range in {
				s += r[j] * v
			}
			if l+1 < len(t.W) {
				s = math.Tanh(s)
			}
			y[i] = s
		}
	}
	return a
}

func (t *Net) score(x []float64) float64 { a := t.forward(x); return a[len(a)-1][0] }

func (t *Net) back(a [][]float64, g float64, grad [][]float64) {
	d := []float64{g}
	for l := len(t.W) - 1; l >= 0; l-- {
		in, w := a[l], t.W[l]
		nd := make([]float64, len(in))
		for i, e := range d {
			o := i * (t.N[l] + 1)
			for j, v := range in {
				grad[l][o+j] += e * v
				nd[j] += e * w[o+j]
			}
			grad[l][o+t.N[l]] += e
		}
		if l > 0 {
			for j := range nd {
				nd[j] *= 1 - in[j]*in[j]
			}
		}
		d = nd
	}
}

func (t *Net) zero() [][]float64 {
	g := make([][]float64, len(t.W))
	for l := range g {
		g[l] = make([]float64, len(t.W[l]))
	}
	return g
}

type Adam struct {
	m, v [][]float64
	t    int
	lr   float64
}

func (o *Adam) step(n *Net, g [][]float64, scale float64) {
	if o.m == nil {
		o.m, o.v = n.zero(), n.zero()
	}
	o.t++
	c1, c2 := 1-math.Pow(0.9, float64(o.t)), 1-math.Pow(0.999, float64(o.t))
	for l := range g {
		for i := range g[l] {
			x := g[l][i] * scale
			o.m[l][i] = 0.9*o.m[l][i] + 0.1*x
			o.v[l][i] = 0.999*o.v[l][i] + 0.001*x*x
			n.W[l][i] -= o.lr * o.m[l][i] / c1 / (math.Sqrt(o.v[l][i]/c2) + 1e-8)
		}
	}
}

func loadNet(f string) *Net {
	b, err := os.ReadFile(f)
	if err != nil {
		panic(err)
	}
	t := &Net{}
	if err := json.Unmarshal(b, t); err != nil {
		panic(err)
	}
	return t
}
