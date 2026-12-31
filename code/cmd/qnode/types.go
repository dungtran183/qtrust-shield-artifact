package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
)

type Hash [32]byte

const (
	kProp = iota + 1
	kPrep
	kCom
	kVC
	kJProp
	kJVote
	kTO
	kSync
	kFinal
	xVote
	xProp
	xPrep
	xPC
	xCom
	xDC
	xVC
	xRemoved
	cTx
	cCmd
	cStart
	cStop
)
const (
	dCommit = 1
	dAbort  = 2
)
const (
	pPBFT = 0
	pJolt = 1
	pWeak = 2
)

type Cfg struct {
	K, N           int
	Base           int
	Accts          int
	Proto          int
	Batch          int
	Shield         string
	Byz            []bool
	Shard          []int
	ByzMode        string
	MeanMs         float64
	SdMs           float64
	Tick           float64
	Timeout        float64
	XTimeout       float64
	Dir            string
	Mem            [][]int
	Dur, Drain     float64
	R7, Rota, Meas bool
	Epoch          int
	Lag            float64
	Late           []bool
}

type Tx struct {
	ID       uint64
	From, To int32
	Amt      int64
	Src, Dst int16
	Mig      bool
	T0       int64
	Sig      []byte
}

func (t *Tx) dig() []byte {
	b := make([]byte, 0, 48)
	b = binary.LittleEndian.AppendUint64(b, t.ID)
	b = binary.LittleEndian.AppendUint32(b, uint32(t.From))
	b = binary.LittleEndian.AppendUint32(b, uint32(t.To))
	b = binary.LittleEndian.AppendUint64(b, uint64(t.Amt))
	b = binary.LittleEndian.AppendUint32(b, uint32(t.Src)<<16|uint32(uint16(t.Dst)))
	if t.Mig {
		b = append(b, 1)
	}
	h := sha256.Sum256(b)
	return h[:]
}

const (
	oLocal = iota + 1
	oVote
	oMig
	oApply
	oInstall
)

type Op struct {
	K  uint8
	T  Tx
	DC *Cert
}

func (o *Op) key() uint64 { return o.T.ID<<3 | uint64(o.K) }

type Cmd struct {
	On   bool
	P    int
	ID   int
	T0   int64
	Auto bool
}
type Block struct {
	Sh     int16
	In     int32
	Round  int32
	H      int32
	Parent Hash
	QC     *Cert
	V      int32
	Mu     int64
	Ops    []Op
	Cmd    Cmd
}

func (b *Block) hash() Hash { j, _ := json.Marshal(b); return sha256.Sum256(j) }

type F struct {
	K   uint8
	Sh  int16
	In  int32
	V   int32
	H   int32
	Blk Hash
	Tx  uint64
	D   uint8
	Amt int64
}

func (f F) dig() []byte {
	b := make([]byte, 0, 80)
	b = append(b, f.K, f.D)
	for _, x := range []int32{int32(f.Sh), f.In, f.V, f.H} {
		b = binary.LittleEndian.AppendUint32(b, uint32(x))
	}
	b = append(b, f.Blk[:]...)
	b = binary.LittleEndian.AppendUint64(b, f.Tx)
	b = binary.LittleEndian.AppendUint64(b, uint64(f.Amt))
	h := sha256.Sum256(b)
	return h[:]
}

type Cert struct {
	F
	Who []int32
	Sig [][]byte
	Rep []int64
}
type Msg struct {
	F
	From  int32
	Sig   []byte
	Block *Block
	QC    *Cert
	List  []*Msg
	Certs []*Cert
	T     *Tx
	C     *Cmd
	At    int64
}

func key(id int) ed25519.PrivateKey {
	s := sha256.Sum256([]byte(fmt.Sprintf("qnode-test-key-%d", id)))
	return ed25519.NewKeyFromSeed(s[:])
}
