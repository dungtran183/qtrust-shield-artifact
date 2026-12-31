package main

import "math"

const (
	mPropose = iota
	mPrepare
	mCommit
	mVC
	mFinal
	mTimer
	mTick
	jProp
	jVote
	jTO
	jSync
	jTimer
	mOp
	mArrive
	mSwitch
	mCtl
	mEpoch
	mDraw

	xVote
	xStart
	xPropose
	xPrepare
	xPC
	xCommit
	xDC
	xVC
	xTimer
	xRelease
	xRefTO
)

const (
	pPBFT = iota
	pJolt
	pMajority
	pTrusted
)
const (
	dNone = iota
	dCommit
	dAbort
)

type Msg struct {
	kind   uint8
	d      uint8
	v      int16
	inst   int16
	lockV  int16
	from   int32
	to     int32
	h      int32
	blk    int32
	lockB  int32
	tx     int32
	sh     int32
	shardT int32
	rep    float32
}
type Ev struct {
	t   float64
	seq uint64
	m   Msg
}

type Heap []Ev

func less(a, b *Ev) bool { return a.t < b.t || (a.t == b.t && a.seq < b.seq) }
func (h *Heap) push(e Ev) {
	*h = append(*h, e)
	a := *h
	i := len(a) - 1
	for i > 0 {
		p := (i - 1) >> 2
		if !less(&e, &a[p]) {
			break
		}
		a[i] = a[p]
		i = p
	}
	a[i] = e
}
func (h *Heap) pop() Ev {
	a := *h
	top := a[0]
	n := len(a) - 1
	e := a[n]
	a = a[:n]
	*h = a
	if n == 0 {
		return top
	}
	i := 0
	for {
		c := i<<2 + 1
		if c >= n {
			break
		}
		m := c
		for k := c + 1; k < c+4 && k < n; k++ {
			if less(&a[k], &a[m]) {
				m = k
			}
		}
		if !less(&a[m], &e) {
			break
		}
		a[i] = a[m]
		i = m
	}
	a[i] = e
	return top
}

type Rng uint64

func (r *Rng) u() uint64 {
	*r += 0x9E3779B97F4A7C15
	z := uint64(*r)
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}
func (r *Rng) f() float64    { return float64(r.u()>>11) / (1 << 53) }
func (r *Rng) n(n int) int   { return int(r.u() % uint64(n)) }
func (r *Rng) exp() float64  { return -math.Log(1 - r.f()) }
func (r *Rng) norm() float64 { return math.Sqrt(-2*math.Log(1-r.f())) * math.Cos(2*math.Pi*r.f()) }

type Rules struct {
	R1, R2, R3, R4, R5 bool
	R5Pre              bool
	R5NoFreeze         bool
	R5NoRef            bool
	CertLock           bool
	LateGuard          bool
	Carry              bool
	FilterOnly         bool `json:",omitempty"`
	Drain              bool `json:",omitempty"`
	LockStrict         bool `json:",omitempty"`
}

type Params struct {
	Name     string  `json:"name"`
	K        int     `json:"k"`
	N        int     `json:"n"`
	F        float64 `json:"F"`
	Commit   string  `json:"commit"`
	Rules    Rules   `json:"rules"`
	Rho      int     `json:"rho"`
	EpochH   int     `json:"epoch_h"`
	SwEpoch  bool    `json:"sw_epoch"`
	StateMB  float64 `json:"state_mb"`
	Attack   string  `json:"attack"`
	SwEvery  float64 `json:"sw_every"`
	MigRate  float64 `json:"mig_rate"`
	Redraws  int     `json:"redraws"`
	ByzMode  string  `json:"byz"`
	Proto    int     `json:"proto"`
	Rate     float64 `json:"rate"`
	Cross    float64 `json:"cross"`
	Hot      float64 `json:"hot"`
	Accts    int     `json:"accts"`
	Batch    int     `json:"batch"`
	Dur      float64 `json:"dur"`
	Drain    float64 `json:"drain"`
	GST      float64 `json:"gst"`
	XTimeout float64 `json:"xto"`
	Seed     uint64  `json:"seed"`
	Agent    string  `json:"agent,omitempty"`
	RateHi   float64 `json:"rate_hi,omitempty"`
	Phase    float64 `json:"phase,omitempty"`
	Streams  bool    `json:"streams,omitempty"`
	Guard    int     `json:"guard,omitempty"`
	Rota     bool    `json:"rota,omitempty"`
	Meas     bool    `json:"meas,omitempty"`
	Trace    string  `json:"trace,omitempty"`
	TrLo     int     `json:"tr_lo,omitempty"`
	TrHi     int     `json:"tr_hi,omitempty"`
	Wins     int     `json:"wins,omitempty"`
	Win0     int     `json:"win0,omitempty"`
	WinOff   int     `json:"win_off,omitempty"`
	Policy   string  `json:"policy,omitempty"`
	Net      string  `json:"net,omitempty"`
	Every    float64 `json:"every,omitempty"`
	MigMax   int     `json:"mig_max,omitempty"`
	XPer     int     `json:"xper,omitempty"`
	VPer     int     `json:"vper,omitempty"`
	Ideal    bool    `json:"ideal,omitempty"`
	Retry    int     `json:"retry,omitempty"`
	CapMu    bool    `json:"cap_mu,omitempty"`
	SlowAt   float64 `json:"slow_at,omitempty"`
	Slow     float64 `json:"slow,omitempty"`
	Onset    float64 `json:"onset,omitempty"`
	Ckpt     int     `json:"ckpt,omitempty"`
}

const (
	opLocal = iota
	opVoteSrc
	opVoteDst
	opApply
	opRelease
	opRefVote
	opRefAbort
	opMig
	opInstall
	opBoundary
	opClosed
	opDrain
)

type Op struct {
	k  uint8
	d  uint8
	tx int32
}

const (
	kSwitch = 1 + iota
	kMove
	kRedraw
	kSched
	kClose
)

type Cmd struct {
	k  uint8
	p  int
	a  int32
	id int32
	t0 float64
	fb bool
}
type Block struct {
	ops              []Op
	cmd              Cmd
	h, parent, round int32
	inst             int16
	stop             bool
	after            bool
	bad              bool
	nfin             int32
	m                float64
}
type Tx struct {
	t0             float64
	src, dst       int16
	epoch          int16
	a, b           int32
	amt            int64
	vS, vD         uint8
	resv           uint8
	apS, apD       uint8
	dec            uint8
	qS, qD         bool
	refS, refD     uint8
	refDone        bool
	tLock          float64
	spent, crossed bool
	mig            bool
	try            uint8
	again          bool
	x              *XInst
}
type Tally struct {
	kind uint8
	inst int16
	v    int16
	h    int32
	blk  int32
	n    int32
}
type Val struct {
	id, sh       int32
	byz, wait    bool
	h, last      int32
	inst, v      int16
	lockV        int16
	prop         int32
	lockB        int32
	proto        uint8
	prep, com    bool
	busy, egress float64
	tal          []Tally
	back         []Msg
	vcs          []Msg
	proposedV    int32

	rnd, votedR int32
	hiQ         int32
	hiR         int32
	tcR, tcHi   int32
	fails       int32
	rfin        int32
	est         []float64
	med         float64
	reps        []float64
	repB        int32
	toAt, tcM   float64
	toR, tcMR   int32
	seen        float64
	seenR       int32
}

type XMem struct {
	v, lockV         int16
	prep, com, lockD uint8
	on, done         bool
}
type XCo struct {
	v                 int16
	started, proposed bool
	nvc               int16
	hiV               int16
	hiD               uint8
	np, nc            [3]int16
	pc, dc            [3]bool
}
type XInst struct {
	mem   []XMem
	ids   []int32
	co    []XCo
	certS bool
	certD bool
	q     int16
}

type Res struct {
	S1, S2, S3Neg, S3Diff, Unbacked      int
	Miss                                 int
	OpenAtDraw                           int
	Conserve                             bool
	FirstViol                            float64
	Stuck, Undecided, MigOpen            int
	Offered, LocalOK, LocalNo            int
	CrossC, CrossA, Expired              int
	Rejected                             int
	LatL, LatX, Lock                     []float64
	Msgs, Bytes                          float64
	XMsgs, XBytes                        float64
	Events                               uint64
	MaxByz                               int
	Draws, BadDraws                      int
	Blocks, VChg                         int
	Switches                             int
	SwDelay, Gap, Pause, Outage, Unavail []float64
	MigOK, MigAb, MigRef, AbFrozen       int

	OffX, OpenDst, OneSided     int
	PendL, PendX                int
	LocalIn30, CrossIn30        int
	SwAsked, SwDue, SwIn30      int
	MigAsked                    int
	Again                       int
	HotOff, HotX                int
	LoadShare                   []int
	Holds, Falls                int
	FallAt                      []float64
	Busy, ShieldBusy, HonestSec float64
}

type swRec struct {
	t0 float64
	n  int32
	fb bool
}

type Sim struct {
	p       Params
	r       Rng
	ra      *Rng
	rc      *Rng
	rk      *Rng
	q       Heap
	seq     uint64
	now     float64
	vals    []Val
	mem     [][]int32
	blocks  []Block
	txs     []Tx
	bal     []int64
	held    []int64
	home    []int16
	route   []int16
	frozen  []int32
	drain   []int32
	refs    []int32
	fast    [][]Op
	slow    [][]Op
	migq    [][]int32
	cmdq    [][]Cmd
	canon   [][]int32
	idx     []int32
	instNo  []int16
	proto   []uint8
	h0      []map[int16]int32
	nb      int32
	failR   []int32
	holdTo  []int16
	next    []Cmd
	pend    []bool
	open    []int32
	epoch   int16
	bpend   bool
	sched   bool
	early   int
	nclosed int
	tBound  float64
	newEp   []bool
	lastFin []float64
	closeAt []float64
	sw      map[[2]int32]*swRec
	bm      float64
	nowN    []int32
	tgt     []int
	cmdID   int32
	tv, tc  float64
	sv      float64
	res     Res
	stop    bool
	total   int64
	mu, sg  float64
	ctlDone int
	ag      []Agent
	ttx     [][2]int32
	tnext   int
	tail    []uint32
	hot     []bool
	pol     Policy
}

func (s *Sim) at(t float64, m Msg) { s.seq++; s.q.push(Ev{t, s.seq, m}) }

func (s *Sim) delay() float64 { return math.Exp(s.mu + s.sg*s.r.norm()) }

const bw = 1e9 / 8

func (s *Sim) send(t float64, m Msg, bytes float64) {
	v := &s.vals[m.from]
	if v.egress < t {
		v.egress = t
	}
	v.egress += bytes / bw
	d := s.delay()
	if t < s.p.GST {
		d += s.adversarialDelay(&m)
	}
	s.res.Msgs++
	s.res.Bytes += bytes
	if m.kind >= xVote {
		s.res.XMsgs++
		s.res.XBytes += bytes
	}
	if m.from == m.to {
		d = 0
	}
	s.at(v.egress+d, m)
}

func (s *Sim) adversarialDelay(m *Msg) float64 {
	switch s.p.Attack {
	case "switch-now":
		if (m.kind == mCommit || m.kind == jVote) && s.idx[m.to]%8 != 0 {
			return 4
		}
	case "hide-dc":
		if m.kind == xDC && (s.vals[m.to].sh == int32(s.txs[m.tx].src) || s.idx[m.to]%8 != 0) {
			return 5 * s.p.XTimeout
		}
	case "stall":
		if m.kind == mCommit && s.vals[m.to].sh == 0 {
			return 15
		}
	case "delay-dc":
		if m.kind == xDC && s.vals[m.to].sh == int32(s.txs[m.tx].src) && m.tx%4 == 0 {
			return 3 * s.p.XTimeout
		}
	}
	return 0
}

func (s *Sim) quorum(proto uint8, n int) int32 {
	switch proto {
	case pMajority:
		return int32(n/2 + 1)
	case pTrusted:
		return int32((n-1)/2 + 1)
	}
	return int32(2*n/3 + 1)
}

func (s *Sim) certSize() float64 { return 200 + 64*math.Floor(2*float64(s.p.N)/3+1) }

func (s *Sim) leader(sh, h int32, inst, v int16) int32 {
	m := s.mem[sh]
	return m[(int(inst)+int(h-s.h0[sh][inst])+int(v)-1)%len(m)]
}
func (s *Sim) jleader(sh int32, inst int16, r int32) int32 {
	m := s.mem[sh]
	return m[(int(inst)+int(r)-1)%len(m)]
}

func NewSim(p Params, tv, sv float64) *Sim {
	s := &Sim{p: p, r: Rng(p.Seed*1000003 + 17), tv: tv, tc: 5e-6, sv: sv, sw: map[[2]int32]*swRec{}}
	s.ra, s.rc, s.rk = &s.r, &s.r, &s.r
	if p.Streams {
		for i, q := range []**Rng{&s.ra, &s.rc, &s.rk} {
			x := Rng(p.Seed*1000003 + 17 + uint64(i+1)<<40)
			y := Rng(x.u())
			*q = &y
		}
	}
	mean, sd := 0.1, 0.05
	if p.Slow > 0 && p.SlowAt == 0 {
		mean, sd = mean*p.Slow, sd*p.Slow
	}
	s.sg = math.Sqrt(math.Log(1 + sd*sd/mean/mean))
	s.mu = math.Log(mean) - s.sg*s.sg/2
	shards := p.K
	if p.Commit == "ahl" {
		shards++
	}
	tot := shards * p.N
	s.vals = make([]Val, tot)
	s.idx = make([]int32, tot)
	nb := int(p.F * float64(tot))
	s.nb = int32(nb)
	for i := 0; i < nb && p.Onset == 0; i++ {
		s.vals[i].byz = true
	}
	s.mem = make([][]int32, shards)
	s.fast, s.slow = make([][]Op, shards), make([][]Op, shards)
	s.migq, s.cmdq = make([][]int32, shards), make([][]Cmd, shards)
	s.canon, s.instNo, s.proto = make([][]int32, shards), make([]int16, shards), make([]uint8, shards)
	s.h0, s.next, s.pend = make([]map[int16]int32, shards), make([]Cmd, shards), make([]bool, shards)
	s.open, s.newEp, s.lastFin = make([]int32, shards), make([]bool, shards), make([]float64, shards)
	s.closeAt = make([]float64, shards)
	s.failR, s.holdTo = make([]int32, shards), make([]int16, shards)
	for i := range s.holdTo {
		s.holdTo[i] = -1
	}
	s.nowN, s.tgt = make([]int32, shards), make([]int, shards)
	for i := range s.canon {
		s.canon[i] = []int32{-1}
		s.proto[i] = uint8(p.Proto)
		s.tgt[i] = p.Proto
		s.h0[i] = map[int16]int32{0: 1}
	}
	s.assign(tot)
	n := p.K * p.Accts
	if p.Trace != "" {
		s.loadWindow()
		n = len(s.tail)
	}
	s.bal, s.held, s.home, s.route = make([]int64, n), make([]int64, n), make([]int16, n), make([]int16, n)
	s.frozen, s.refs, s.drain = make([]int32, n), make([]int32, n), make([]int32, n)
	for i := range s.bal {
		s.bal[i] = 1000
		if s.tail == nil {
			s.home[i] = int16(i / p.Accts)
		} else {
			s.home[i] = int16(s.tail[i] % uint32(p.K))
			s.bal[i] = 1e9
			s.total += 1e9 - 1000
		}
		s.route[i] = s.home[i]
		s.frozen[i], s.drain[i] = -1, -1
		s.total += 1000
	}
	for i := range s.vals {
		v := &s.vals[i]
		v.id, v.h, v.last, v.proto = int32(i), 1, -1, uint8(p.Proto)
	}
	for i := range s.vals {
		s.enter(0, &s.vals[i])
	}
	for sh := 0; sh < p.K; sh++ {
		if s.tail == nil || sh == 0 {
			s.at(s.ra.exp()*0.1, Msg{kind: mArrive, sh: int32(sh)})
		}
		if p.SwEvery > 0 {
			s.at(10+s.rk.f()*p.SwEvery, Msg{kind: mCtl, d: 1, sh: int32(sh)})
		}
	}
	if p.MigRate > 0 {
		s.at(10+s.rk.exp()/p.MigRate, Msg{kind: mCtl, d: 2})
	}
	if p.Redraws > 0 {
		s.at(20, Msg{kind: mCtl, d: 3, v: 1})
	}
	if p.Attack == "switch-now" || p.Attack == "havoc" {
		s.at(5, Msg{kind: mCtl})
	}
	if p.SlowAt > 0 {
		s.at(p.SlowAt, Msg{kind: mCtl, d: 6})
	}
	if p.Onset > 0 {
		s.at(p.Onset, Msg{kind: mCtl, d: 5})
	}
	if s.pol != nil {
		s.at(p.Every, Msg{kind: mCtl, d: 7})
	}
	if p.Agent != "" {
		s.newAgents()
	}
	s.res.FirstViol = -1
	return s
}

func (s *Sim) assign(tot int) {
	perm := make([]int32, tot)
	for i := range perm {
		perm[i] = int32(i)
	}
	for i := tot - 1; i > 0; i-- {
		j := s.rc.n(i + 1)
		perm[i], perm[j] = perm[j], perm[i]
	}
	for sh := 0; sh < tot/s.p.N; sh++ {
		s.mem[sh] = append([]int32(nil), perm[sh*s.p.N:(sh+1)*s.p.N]...)
		c := 0
		for i, id := range s.mem[sh] {
			s.vals[id].sh, s.idx[id] = int32(sh), int32(i)
			if id < s.nb {
				c++
			}
		}
		if c > s.res.MaxByz {
			s.res.MaxByz = c
		}
	}
	s.res.Draws++
	for sh := 0; sh < s.p.K; sh++ {
		c := 0
		for _, id := range s.mem[sh] {
			if id < s.nb {
				c++
			}
		}
		if c > (s.p.N-1)/3 {
			s.res.BadDraws++
			break
		}
	}
}

func (s *Sim) violate(c *int) {
	*c++
	if s.res.FirstViol < 0 {
		s.res.FirstViol = s.now
	}
}
