package main

import (
	"bufio"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

type SwRec struct {
	ID int
	T  int64
	T0 int64
}
type FinRec struct {
	ID uint64
	T  int64
}
type BlkRec struct {
	H     int32
	In    int32
	Hash  string
	Ops   int
	P, To int
	Led   Led
}
type Log struct {
	ID, Shard int
	Byz       bool
	Blocks    []BlkRec
	Fin       []FinRec
	Switch    []SwRec
	Falls     []int64
	Bal       map[int32]int64
	Held      int64
	Frozen    int
	OpenRefs  int
	Commit    []uint64
	Votes     map[uint64]uint8
	Installed []uint64
	Bad       int
	Fatal     string
	Rejected  int
	Refused   int
	ShieldNs  int64
	ShieldN   int64
	ExecNs    int64
	ExecOps   int64
	CPU       float64
	Msgs      int64
	Verifies  int64
}

type Node struct {
	id   int
	sh   int16
	c    *Cfg
	byz  bool
	sk   ed25519.PrivateKey
	pub  []ed25519.PublicKey
	ev   chan func()
	self []*Msg
	out  []chan *Msg
	rnd_ *rand.Rand
	mu   float64
	sg   float64
	seen map[[32]byte]bool
	log  Log
	run  bool

	inst, h, h0 int32
	proto       int
	last, start Hash
	root        *St
	blocks      map[Hash]*Block
	st          map[Hash]*St
	votes       map[string]*Cert
	vcs         map[int32]map[int32]*Msg
	back        []*Msg
	gen         int
	fast, slow  []Op
	migs        []Tx
	cmds        []Cmd
	cmdDone     int
	x           map[uint64]*XI

	view              int32
	prop              Hash
	prepSent, comSent bool
	lock              *Cert
	lockB             *Block
	proposed          map[int32]bool

	rnd, voted, fails int32
	hiQC              *Cert
	tcR, tcHi         int32
	tcL               []*Msg
	finR              int32
	est               []int64
	propAt, toAt      time.Time
	propR, toR        int32
	comC              *Cert

	rejected, refused int
	shieldNs, shieldN int64
}

func (n *Node) now() int64 { return time.Now().UnixNano() }
func (n *Node) after(sec float64, f func()) {
	time.AfterFunc(time.Duration(sec*1e9), func() { n.ev <- f })
}
func (n *Node) fatal(s string) {
	if n.log.Fatal == "" {
		n.log.Fatal = s
	}
}

func (n *Node) sign(m *Msg) {
	m.From = int32(n.id)
	m.Sig = ed25519.Sign(n.sk, m.F.dig())
}
func (n *Node) ok(m *Msg) bool {
	if m.From < 0 || int(m.From) >= len(n.c.Shard) {
		return false
	}
	n.log.Verifies++
	return ed25519.Verify(n.pub[m.From], m.F.dig(), m.Sig)
}

func (n *Node) certOK(c *Cert) bool {
	need, two := n.q(), false
	switch c.K {
	case kPrep, kCom:
		need = n.qp(n.proto)
	case xPrep, xCom:
		need, two = n.qx(), true
	}
	if len(c.Who) < need || len(c.Who) != len(c.Sig) || (len(c.Rep) > 0 && len(c.Rep) != len(c.Who)) {
		return false
	}
	d := c.F.dig()
	h := sha256.New()
	h.Write(d)
	for i := range c.Who {
		fmt.Fprint(h, c.Who[i])
		h.Write(c.Sig[i])
		if len(c.Rep) > 0 {
			fmt.Fprint(h, "/", c.Rep[i], "/")
		}
	}
	var k [32]byte
	h.Sum(k[:0])
	if n.seen[k] {
		return true
	}
	dup := map[int32]bool{}
	for i, w := range c.Who {
		if dup[w] || w < 0 || int(w) >= len(n.c.Shard) {
			return false
		}
		if s := n.c.Shard[w]; s != int(c.Sh) && !(two && s == int(c.In)) {
			return false
		}
		dup[w] = true
		n.log.Verifies++
		if len(c.Rep) > 0 {
			f := c.F
			f.Amt = c.Rep[i]
			d = f.dig()
		}
		if !ed25519.Verify(n.pub[w], d, c.Sig[i]) {
			return false
		}
	}
	n.seen[k] = true
	return true
}

func (n *Node) txOK(t *Tx) bool {
	h := sha256.New()
	d := t.dig()
	h.Write(d)
	h.Write(t.Sig)
	var k [32]byte
	h.Sum(k[:0])
	if n.seen[k] {
		return true
	}
	n.log.Verifies++
	if !ed25519.Verify(n.pub[len(n.pub)-1], d, t.Sig) {
		return false
	}
	n.seen[k] = true
	return true
}

func (n *Node) send(to int, m *Msg) {
	if n.byz && n.c.ByzMode == "silent" {
		return
	}
	if to == n.id {
		n.self = append(n.self, m)
		return
	}
	n.log.Msgs++
	d := time.Duration(math.Exp(n.mu+n.sg*n.rnd_.NormFloat64()) * 1e9)
	if n.c.Late[to] && m.K <= kFinal {
		d += time.Duration(n.c.Lag * 1e9)
	}
	ch := n.out[to]
	time.AfterFunc(d, func() { ch <- m })
}

func (n *Node) handle(m *Msg) {
	switch m.K {
	case cStop:
		n.finish()
	case cStart:
		d := time.Until(time.Unix(0, m.At))
		time.AfterFunc(d, func() {
			n.ev <- func() {
				if !n.run {
					n.run = true
					n.reset(true)
					n.replay()
				}
			}
		})
		return
	case cTx:
		t := *m.T
		if !n.txOK(&t) {
			return
		}
		switch {
		case t.Mig && t.Src == n.sh:
			n.migs = append(n.migs, t)
		case t.Mig || t.Src != t.Dst:
			n.slow = append(n.slow, Op{K: oVote, T: t})
		default:
			n.slow = append(n.slow, Op{K: oLocal, T: t})
		}
		return
	case cCmd:
		n.cmds = append(n.cmds, *m.C)
		return
	}
	if m.K != xPC && m.K != xDC && !n.ok(m) {
		return
	}
	switch {
	case m.K == xRemoved:
		n.onRemoved(m)
	case m.K >= xVote:
		n.onX(m)
	case !n.run:
		n.back = append(n.back, m)
	default:
		t0, k := time.Now(), n.log.ExecOps
		n.onCons(m)
		if m.K == kProp || m.K == kJProp {
			n.log.ExecNs += time.Since(t0).Nanoseconds()
			if m.Block != nil {
				n.log.ExecOps = k + int64(len(m.Block.Ops))
			}
		}
	}
}

func (n *Node) record(b *Block, h Hash, s *St) {
	t := n.now()
	to := -1
	if b.Cmd.On {
		to = b.Cmd.P
	}
	n.log.Blocks = append(n.log.Blocks, BlkRec{b.H, b.In, hex.EncodeToString(h[:8]), len(b.Ops), n.proto, to, s.led})
	for id, ok := range s.loc {
		if ok {
			n.log.Fin = append(n.log.Fin, FinRec{id, t})
		}
	}
	for _, id := range s.cr {
		n.log.Fin = append(n.log.Fin, FinRec{id, t})
		n.log.Commit = append(n.log.Commit, id)
	}
	tx := map[uint64]*Tx{}
	for i := range b.Ops {
		tx[b.Ops[i].T.ID] = &b.Ops[i].T
	}
	for _, f := range s.out {
		if f.K == xVote {
			n.xjoin(*tx[f.Tx], f)
			continue
		}
		m := &Msg{F: f, T: tx[f.Tx]}
		n.sign(m)
		for _, i := range n.c.Mem[tx[f.Tx].Dst] {
			n.send(i, m)
		}
	}
	s.out, s.loc, s.cr = nil, nil, nil
}

func (n *Node) finish() {
	l := &n.log
	l.ID, l.Shard, l.Byz, l.Bad, l.Rejected, l.Refused, l.ShieldNs, l.ShieldN = n.id, int(n.sh), n.byz, n.root.bad, n.rejected, n.refused, n.shieldNs, n.shieldN
	l.Bal = map[int32]int64{}
	for a, x := range n.root.ac {
		if x.Res {
			l.Bal[a] = x.Bal
			l.Held += x.Held
			l.OpenRefs += int(x.Refs)
			if x.Frz != 0 {
				l.Frozen++
			}
		}
	}
	l.Votes = map[uint64]uint8{}
	for id, x := range n.root.tx {
		l.Votes[id] = x.Vote | x.Applied<<2
	}
	for k := range n.root.done {
		if k&7 == oInstall {
			l.Installed = append(l.Installed, k>>3)
		}
	}
	var u syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &u)
	l.CPU = float64(u.Utime.Sec+u.Stime.Sec) + float64(u.Utime.Usec+u.Stime.Usec)/1e6
	j, _ := json.Marshal(l)
	p := filepath.Join(n.c.Dir, fmt.Sprintf("node%d.json", n.id))
	os.WriteFile(p+".tmp", j, 0o644)
	os.Rename(p+".tmp", p)
	os.Exit(0)
}

func runNode(id int, c *Cfg) {
	tot := c.K * c.N
	n := &Node{id: id, sh: int16(c.Shard[id]), c: c, byz: c.Byz[id], sk: key(id), ev: make(chan func(), 1<<17), out: make([]chan *Msg, tot),
		rnd_: rand.New(rand.NewSource(int64(id)*7919 + time.Now().UnixNano())), seen: map[[32]byte]bool{}, x: map[uint64]*XI{},
		h: 1, proto: c.Proto, root: newSt(nil), blocks: map[Hash]*Block{}, st: map[Hash]*St{}, votes: map[string]*Cert{}}
	mean, sd := c.MeanMs/1000, c.SdMs/1000
	n.sg = math.Sqrt(math.Log(1 + sd*sd/mean/mean))
	n.mu = math.Log(mean) - n.sg*n.sg/2
	for i := 0; i <= tot; i++ {
		n.pub = append(n.pub, key(i).Public().(ed25519.PublicKey))
	}
	for i := 0; i < c.Accts; i++ {
		n.root.ac[int32(int(n.sh)*c.Accts+i)] = Acct{Bal: 1000, Res: true}
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", c.Base+id))
	if err != nil {
		panic(err)
	}
	go func() {
		for {
			co, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				d := gob.NewDecoder(bufio.NewReaderSize(co, 1<<16))
				for {
					m := new(Msg)
					if d.Decode(m) != nil {
						return
					}
					n.ev <- func() { n.handle(m) }
				}
			}()
		}
	}()
	for i := 0; i < tot; i++ {
		if i == id {
			continue
		}
		n.out[i] = make(chan *Msg, 1<<14)
		w := dial(c.Base + i)
		go func(ch chan *Msg) {
			bw := bufio.NewWriterSize(w, 1<<16)
			e := gob.NewEncoder(bw)
			for m := range ch {
				if e.Encode(m) != nil {
					for range ch {
					}
				}
				if len(ch) == 0 {
					bw.Flush()
				}
			}
		}(n.out[i])
	}
	fmt.Println("ready")
	for f := range n.ev {
		f()
		for len(n.self) > 0 {
			m := n.self[0]
			n.self = n.self[1:]
			n.handle(m)
		}
	}
}

func dial(port int) net.Conn {
	for {
		co, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return co
		}
		time.Sleep(50 * time.Millisecond)
	}
}
