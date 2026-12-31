package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"
	"time"
)

type block struct {
	round, parent, height int
	stop                  bool
}

const maxR = 4

type member struct {
	vote [maxR + 1]uint8
	to   [maxR + 1]uint8
}

var (
	blocks      []block
	R, nh, f, q int
	variant     string
	byRound     [maxR + 1][]int
	maxH        = 0
)

type state [6]member

func (s *state) canon() {
	m := s[:nh]
	sort.Slice(m, func(i, j int) bool {
		a, b := &m[i], &m[j]
		for r := 1; r <= R; r++ {
			if a.vote[r] != b.vote[r] {
				return a.vote[r] < b.vote[r]
			}
			if a.to[r] != b.to[r] {
				return a.to[r] < b.to[r]
			}
		}
		return false
	})
}

func (s *state) certified(b int) bool {
	if b == 0 {
		return true
	}
	c := f
	for i := 0; i < nh; i++ {
		if int(s[i].vote[blocks[b].round]) == b {
			c++
		}
	}
	return c >= q
}

func (s *state) final() (fin []bool) {
	fin = make([]bool, len(blocks))
	for c := 1; c < len(blocks); c++ {
		b := blocks[c].parent
		if blocks[c].round == blocks[b].round+1 && s.certified(c) && s.certified(b) {
			for x := b; x != 0; x = blocks[x].parent {
				fin[x] = true
			}
		}
	}
	return
}

func afterStop(b int) bool {
	for x := blocks[b].parent; x != 0; x = blocks[x].parent {
		if blocks[x].stop {
			return true
		}
	}
	return false
}

func (s *state) eligible(b int) bool {
	if b == 0 {
		return variant == "now"
	}
	if !blocks[b].stop || afterStop(b) {
		return false
	}
	return s.final()[b] || variant == "cert" && s.certified(b)
}

func (s *state) violation() string {
	at := make([]int, maxH+3)
	for i := range at {
		at[i] = -1
	}
	put := func(h, id int) bool {
		if at[h] >= 0 && at[h] != id {
			return false
		}
		at[h] = id
		return true
	}
	for b, ok := range s.final() {
		if ok && (variant == "notrunc" || !afterStop(b)) && !put(blocks[b].height, b) {
			return "old instance forks"
		}
	}

	for b := 0; b < len(blocks); b++ {
		if !s.eligible(b) {
			continue
		}
		for x := b; x != 0; x = blocks[x].parent {
			if !put(blocks[x].height, x) {
				return "the new instance builds on a block that is not in the ledger"
			}
		}
		if !put(blocks[b].height+1, len(blocks)+b) {
			return "both instances finalize a block at one height"
		}
	}
	return ""
}

func (s *state) next(emit func(state, string)) {

	var certs [maxR + 1]bool
	certs[0] = true
	for b := 1; b < len(blocks); b++ {
		if s.certified(b) {
			certs[blocks[b].round] = true
		}
	}
	for i := 0; i < nh; i++ {
		m := &s[i]
		if i > 0 && s[i] == s[i-1] {
			continue
		}
		last, known := 0, 0
		for r := 1; r <= R; r++ {
			if m.vote[r] != 0 || m.to[r] != 0 {
				last = r
			}
			if v := int(m.vote[r]); v != 0 && blocks[blocks[v].parent].round > known {
				known = blocks[blocks[v].parent].round
			}
			if h := int(m.to[r]) - 1; h > known {
				known = h
			}
		}
		for r := 1; r <= R; r++ {
			if r < R && m.to[r] == 0 && (last < r || (last == r && m.vote[r] != 0)) {
				for h := known; h <= R; h++ {
					if certs[h] {
						t := *s
						t[i].to[r] = uint8(h) + 1
						emit(t, fmt.Sprintf("member times out in round %d reporting certificate round %d", r, h))
					}
				}
			}
			if last >= r {
				continue
			}
			for _, b := range byRound[r] {
				p := blocks[b].parent
				if !s.certified(p) {
					continue
				}
				if blocks[p].round != r-1 {
					var rep []int
					for k := 0; k < nh; k++ {
						if s[k].to[r-1] != 0 {
							rep = append(rep, int(s[k].to[r-1])-1)
						}
					}
					if len(rep) < q-f {
						continue
					}
					sort.Ints(rep)
					if blocks[p].round < rep[q-f-1] {
						continue
					}
				}
				t := *s
				t[i].vote[r] = uint8(b)
				emit(t, fmt.Sprintf("member votes in round %d for block %d (parent %d, stop %v)", r, b, p, blocks[b].stop))
			}
		}
	}
}

func main() {
	n := flag.Int("n", 4, "members (4 to 8)")
	flag.IntVar(&R, "rounds", 3, "rounds of the old instance (3 or 4)")
	flag.StringVar(&variant, "variant", "final", "final, cert, notrunc, now")
	max := flag.Int("max", 20000000, "state cap")
	honest := flag.Bool("honest", false, "no Byzantine member (Proposition 8 (a) to (c) claims executions of this kind)")
	flag.Parse()
	f = (*n - 1) / 3
	if *honest {
		f = 0
	}
	q = 2**n/3 + 1
	nh = *n - f
	if nh > 6 || R > maxR {
		fmt.Fprintln(os.Stderr, "size not supported")
		os.Exit(2)
	}
	blocks = []block{{}}
	for r := 1; r <= R; r++ {
		for p, k := 0, len(blocks); p < k; p++ {
			for _, st := range []bool{false, true} {
				if st && (blocks[p].stop || afterStop(p)) {
					continue
				}
				byRound[r] = append(byRound[r], len(blocks))
				blocks = append(blocks, block{r, p, blocks[p].height + 1, st})
			}
		}
	}
	maxH = R
	t0 := time.Now()
	type rec struct {
		prev int32
		act  string
	}
	var s0 state
	seen := map[state]int32{s0: 0}
	order := []state{s0}
	recs := []rec{{-1, ""}}
	viol, bad := "", -1
	keep := *max <= 20000000 && R == 3
	finals, joins := 0, 0
	for i := 0; i < len(order) && bad < 0 && len(order) < *max; i++ {
		cur := order[i]
		cur.next(func(t state, a string) {
			if bad >= 0 {
				return
			}
			t.canon()
			if _, ok := seen[t]; ok {
				return
			}
			seen[t] = int32(len(order))
			order = append(order, t)
			if keep {
				recs = append(recs, rec{int32(i), a})
			}
			for b := range blocks {
				if t.eligible(b) {
					joins++
					break
				}
			}
			for _, x := range t.final() {
				if x {
					finals++
					break
				}
			}
			if v := t.violation(); v != "" {
				viol, bad = v, len(order)-1
			}
		})
	}
	if bad >= 0 && keep {
		var tr []string
		for i := bad; i > 0; i = int(recs[i].prev) {
			tr = append(tr, recs[i].act)
		}
		for i := len(tr) - 1; i >= 0; i-- {
			fmt.Fprintf(os.Stderr, "  %2d %s\n", len(tr)-i, tr[i])
		}
	}
	complete := bad < 0 && len(order) < *max
	want := variant != "final"
	b, _ := json.Marshal(map[string]interface{}{"model": "handover", "variant": variant, "n": *n, "f": f, "q": q, "rounds": R, "blocks": len(blocks) - 1,
		"states": len(order), "states_with_final_block": finals, "states_new_instance_live": joins, "complete": complete, "violation": viol,
		"as_expected": (want && bad >= 0) || (!want && complete), "sec": time.Since(t0).Seconds()})
	fmt.Println(string(b))
	if !((want && bad >= 0) || (!want && complete)) {
		os.Exit(1)
	}
}
