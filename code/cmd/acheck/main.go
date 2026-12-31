package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"
)

const (
	D = iota
	C
	M
	B
)
const (
	commit = 1
	abort  = 2
)

var name = [4]string{"D", "C", "M", "B"}

type St struct {
	res    [2]bool
	bal    [2]int8
	rd     int8
	frz    [2]uint8
	lock   [2]uint8
	vote   [4][2]uint8
	app    [4][2]bool
	dec    [4]uint8
	val    [2]int8
	cert   [2]int8
	spent  uint8
	pend   [2]bool
	closed [2]bool
	drawn  bool
}

var variant string
var on [4]bool

func src(i int) int {
	if i == B {
		return 1
	}
	return 0
}

func (x *St) open(i, s int) bool { return x.vote[i][s] == commit && !x.app[i][s] }

func (x *St) refs(s int) bool { return s == 0 && (x.rd > 0 || x.open(D, 0) || x.open(C, 0)) }

func (x *St) free(s int) bool { return x.res[s] && x.frz[s] == 0 && x.lock[s] == 0 }

type step struct {
	l   string
	x   St
	bad string
}

func ops(x *St, s int, pre *St) (out []step) {
	if x.closed[s] && !x.drawn || x.drawn && variant != "oldepoch" {
		return
	}
	add := func(l string, y St) { out = append(out, step{l: fmt.Sprintf("shard %d: %s", s, l), x: y}) }
	fail := func(l string) { out = append(out, step{l: fmt.Sprintf("shard %d: %s", s, l), bad: l}) }
	for i := 0; i < 4; i++ {
		if !on[i] {
			continue
		}

		if x.vote[i][s] == 0 && !x.app[i][s] && !x.drawn {
			y := *x
			y.vote[i][s] = abort
			add("vote abort "+name[i], y)
		}
		may := x.vote[i][s] == 0 || variant == "twice" && x.open(i, s)
		may = may && (!x.app[i][s] || variant == "late") && (!x.pend[s] || x.drawn)
		if may {
			y := *x
			y.vote[i][s] = commit
			ok := true
			switch {
			case i == D && s == 0:
				ok = x.free(0) && x.bal[0]-x.rd >= 1
				y.rd++
			case i == C && s == 0:
				ok = x.free(0)
			case i >= M && s == src(i):
				p := x
				if variant == "pre" {
					p = pre
				}
				ok = x.res[s] && (x.lock[s] == 0 || x.lock[s] == uint8(i+1))
				switch variant {
				case "none":
				case "noref":
					ok = ok && p.frz[s] == 0 && !(s == 0 && p.rd > 0)
				default:
					ok = ok && p.frz[s] == 0 && !p.refs(s)
				}
				y.val[i-M] = x.bal[s]
				y.lock[s] = 0
				if variant != "nofreeze" && variant != "none" {
					y.frz[s] = uint8(i + 1)
				}
			}
			if ok {
				add("vote commit "+name[i], y)
			}
		}
		if x.drawn {
			continue
		}

		if i >= M && s == src(i) && x.free(s) && x.vote[i][s] == 0 && !x.app[i][s] && !x.pend[s] {
			y := *x
			y.lock[s] = uint8(i + 1)
			add("lock a for "+name[i], y)
		}

		if x.dec[i] == 0 {
			continue
		}
		d := x.dec[i]
		if x.app[i][s] {
			if variant == "replay" && i >= M && s != src(i) && d == commit && x.cert[i-M] >= 0 {
				y := *x
				y.res[s], y.bal[s] = true, x.cert[i-M]
				add("install a again for "+name[i], y)
			}
			continue
		}
		y := *x
		y.app[i][s] = true
		switch {
		case i == D && s == 0:
			if d == commit {
				if x.rd < 1 || !x.res[0] {
					fail("the debit finds no reserved balance")
					continue
				}
				y.bal[0]--
			}
			if x.vote[D][0] == commit {
				y.rd--
			}
		case i == C && s == 0 && d == commit:
			if !x.res[0] {
				fail("the credit finds no account")
				continue
			}
			y.bal[0]++
		case i >= M && s == src(i):
			if d == commit {
				if !x.res[s] {
					fail("the removal finds no account")
					continue
				}
				y.cert[i-M], y.res[s], y.bal[s] = x.bal[s], false, 0
			}
			if x.frz[s] == uint8(i+1) {
				y.frz[s] = 0
			}
		case i >= M && d == commit:
			v := x.cert[i-M]
			if variant == "early" && v < 0 {
				v = x.val[i-M]
			}
			if v < 0 {
				continue
			}
			y.res[s], y.bal[s] = true, v
		}
		add(fmt.Sprintf("apply %s %d", name[i], d), y)
	}
	if x.drawn {
		return
	}
	hold := int8(0)
	if s == 0 {
		hold = x.rd
	}
	if x.free(s) && x.bal[s]-hold >= 1 && x.spent < 1 {
		y := *x
		y.bal[s]--
		y.spent++
		add("local spend", y)
	}
	if !x.pend[s] {
		y := *x
		y.pend[s] = true
		if variant != "keeplock" {
			y.lock[s] = 0
		}
		add("boundary pending", y)
	} else {
		o := false
		for i := 0; i < 4; i++ {
			o = o || x.open(i, s)
		}
		if !o {
			y := *x
			y.closed[s] = true
			add("close the epoch", y)
		}
	}
	return
}

func next(x *St) (out []step) {
	if !x.drawn {
		for i := 0; i < 4; i++ {
			if x.dec[i] != 0 || variant == "retire" && (x.closed[0] || x.closed[1]) {
				continue
			}
			v := x.vote[i]
			if v[0] == commit && v[1] == commit {
				y := *x
				y.dec[i] = commit
				out = append(out, step{l: "decide commit " + name[i], x: y})
			}
			if v[0] != 0 || v[1] != 0 {
				y := *x
				y.dec[i] = abort
				out = append(out, step{l: "decide abort " + name[i], x: y})
			}
		}
		if x.closed[0] && x.closed[1] {
			y := *x
			y.drawn = true
			out = append(out, step{l: "draw", x: y})
		}
	}
	for s := 0; s < 2; s++ {
		o := ops(x, s, x)
		out = append(out, o...)
		if variant == "pre" {
			for _, a := range o {
				if a.bad != "" {
					continue
				}
				for _, b := range ops(&a.x, s, x) {
					b.l = a.l + "; " + b.l
					out = append(out, b)
				}
			}
		}
	}
	return
}

func bad(x *St) string {
	transit, moving := int8(0), 0
	for k := 0; k < 2; k++ {
		i := M + k
		if x.dec[i] == commit && x.app[i][src(i)] && !x.app[i][1-src(i)] {
			transit += x.cert[k]
			moving++
		}
	}
	n := moving
	for s := 0; s < 2; s++ {
		if x.res[s] {
			n++
		}
	}
	b2i := func(b bool) int8 {
		if b {
			return 1
		}
		return 0
	}
	switch {
	case x.res[0] && x.res[1]:
		return "S3: a is resident twice"
	case x.bal[0] < 0 || x.bal[1] < 0 || x.res[0] && x.bal[0] < x.rd:
		return "S3: a balance does not cover its reservations"
	case x.app[D][0] && x.rd > 0:
		return "L: a reservation outlives its decision"
	case x.app[M][0] && x.frz[0] == M+1 || x.app[B][1] && x.frz[1] == B+1:
		return "L: a freeze outlives its decision"
	case x.bal[0]+x.bal[1]+transit != 2+b2i(x.app[C][0] && x.dec[C] == commit)-b2i(x.app[D][0] && x.dec[D] == commit)-int8(x.spent):
		return "S3: value is not conserved"
	}
	if x.drawn {
		if x.rd > 0 || x.frz != [2]uint8{} || x.lock != [2]uint8{} || moving > 0 {
			return "L: a reservation, freeze, lock or transfer survives the draw"
		}
		for i := 0; i < 4; i++ {
			for s := 0; s < 2; s++ {
				if x.vote[i][1-s] == commit && !(x.app[i][s] || x.vote[i][s] != commit && x.dec[i] == abort) {
					return "L: a transaction is not settled at the draw"
				}
			}
		}
	}
	if variant != "full" {
		return ""
	}

	if n != 1 {
		return "I1"
	}
	if x.refs(0) && !x.res[0] {
		return "I3"
	}
	for k := 0; k < 2; k++ {
		i := M + k
		s := src(i)
		if x.open(i, s) != (x.frz[s] == uint8(i+1)) || x.open(i, s) && (!x.res[s] || x.bal[s] != x.val[k] || x.refs(s)) {
			return "I4"
		}
	}
	return ""
}

var lockedSteps, lockedReady int

func sticky(x, y *St) string {
	if variant != "full" {
		return ""
	}
	for s := 0; s < 2; s++ {
		if x.lock[s] == 0 || y.lock[s] != x.lock[s] {
			continue
		}
		lockedSteps++
		if !x.refs(s) && x.res[s] && x.frz[s] == 0 {
			lockedReady++
		}
		for _, i := range []int{D, C} {
			if s == src(i) && y.open(i, s) && !x.open(i, s) {
				return "Lemma: a locked account gains a reference"
			}
		}
		if y.rd > x.rd && s == 0 || y.frz[s] != x.frz[s] || y.res[s] != x.res[s] || x.frz[s] != 0 || !x.res[s] {
			return "Lemma: a locked account is reserved, frozen or removed"
		}
	}
	return ""
}

func explore(max int) (map[string]interface{}, bool, []string) {
	x0 := St{res: [2]bool{true, false}, bal: [2]int8{2, 0}, val: [2]int8{-1, -1}, cert: [2]int8{-1, -1}}
	id := map[St]int32{x0: 0}
	order := []St{x0}
	prev, lab := []int32{-1}, []string{""}
	head, edges := []int32{0}, []int32{}
	viol, at := "", int32(-1)
	installs := 0
	for i := 0; i < len(order) && viol == "" && len(order) < max; i++ {
		for _, t := range next(&order[i]) {
			if t.bad != "" {
				viol, at = "S3: "+t.bad, int32(i)
				lab = append(lab, t.l)
				prev = append(prev, int32(i))
				at = int32(len(prev) - 1)
				break
			}
			if v := sticky(&order[i], &t.x); v != "" {
				viol, at = v, int32(len(prev))
				prev, lab = append(prev, int32(i)), append(lab, t.l)
				break
			}
			j, ok := id[t.x]
			if !ok {
				j = int32(len(order))
				id[t.x] = j
				order = append(order, t.x)
				prev, lab = append(prev, int32(i)), append(lab, t.l)
				if t.x.app[M][1] && t.x.dec[M] == commit {
					installs++
				}
				if v := bad(&t.x); v != "" {
					viol, at = v, j
					break
				}
			}
			edges = append(edges, j)
		}
		head = append(head, int32(len(edges)))
	}
	complete := viol == "" && len(order) < max
	if complete {
		cnt := make([]int32, len(order)+1)
		for _, j := range edges {
			cnt[j+1]++
		}
		for i := 1; i < len(cnt); i++ {
			cnt[i] += cnt[i-1]
		}
		pos := append([]int32(nil), cnt...)
		rev := make([]int32, len(edges))
		for i := 0; i+1 < len(head); i++ {
			for _, j := range edges[head[i]:head[i+1]] {
				rev[pos[j]] = int32(i)
				pos[j]++
			}
		}
		can := make([]bool, len(order))
		var q []int32
		for i := range order {
			if order[i].drawn {
				can[i] = true
				q = append(q, int32(i))
			}
		}
		for len(q) > 0 {
			j := q[len(q)-1]
			q = q[:len(q)-1]
			for _, i := range rev[cnt[j]:cnt[j+1]] {
				if !can[i] {
					can[i] = true
					q = append(q, i)
				}
			}
		}
		for i := range can {
			if !can[i] {
				viol, at = "L: the epoch can never end", int32(i)
				break
			}
		}
	}
	var tr []string
	for i := at; i > 0; i = prev[i] {
		tr = append([]string{lab[i]}, tr...)
	}
	return map[string]interface{}{"model": "account", "tx": txName(), "variant": variant, "states": len(order), "transitions": len(edges), "states_after_install": installs, "locked_steps": lockedSteps, "locked_steps_r5_holds": lockedReady,
		"complete": complete, "violation": viol, "trace": tr}, complete, tr
}

func txName() (t string) {
	for i, o := range on {
		if o {
			t += name[i]
		}
	}
	return
}

func main() {
	max := flag.Int("max", 60000000, "state cap")
	flag.StringVar(&variant, "variant", "", "explore one variant only")
	txs := flag.String("tx", "DCM", "transactions of the configuration, a subset of DCMB")
	flag.Parse()
	for i, c := range "DCMB" {
		on[i] = strings.ContainsRune(*txs, c)
	}
	all := []string{"full", "pre", "nofreeze", "noref", "none", "late", "twice", "early", "replay", "retire", "oldepoch", "keeplock"}
	if variant != "" {
		all = []string{variant}
	}
	ok := true
	for _, v := range all {
		variant = v
		t0 := time.Now()
		r, complete, _ := explore(*max)
		good := (r["violation"] == "") == (v == "full") && (v != "full" || complete)
		r["as_expected"], r["sec"] = good, time.Since(t0).Seconds()
		b, _ := json.Marshal(r)
		fmt.Println(string(b))
		ok = ok && good
	}
	if !ok {
		os.Exit(1)
	}
}
