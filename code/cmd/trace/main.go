package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func main() {
	out := flag.String("out", "trace", "prefix of the output files")
	split := flag.Int("split", 0, "report the index of the first transaction of this block")
	flag.Parse()
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	ft, err := os.Create(*out + ".tx")
	must(err)
	fa, err := os.Create(*out + ".acc")
	must(err)
	wt, wa := bufio.NewWriterSize(ft, 1<<20), bufio.NewWriterSize(fa, 1<<20)
	ids := map[[20]byte]uint32{}
	id := func(a string) uint32 {
		var k [20]byte
		for i := range k {
			v, err := strconv.ParseUint(a[2+2*i:4+2*i], 16, 8)
			must(err)
			k[i] = byte(v)
		}
		n, ok := ids[k]
		if !ok {
			n = uint32(len(ids))
			ids[k] = n
			must(binary.Write(wa, binary.LittleEndian, binary.BigEndian.Uint32(k[16:])))
		}
		return n
	}
	var lines, token, failed, special, self, kept, last int
	first, at := -1, -1
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for in.Scan() {
		lines++
		f := strings.Fields(in.Text())
		if len(f) < 5 {
			special++
			continue
		}
		if strings.HasPrefix(f[0], "F-") {
			failed++
			continue
		}
		if f[0] != "ETH" {
			token++
			continue
		}
		b, err := strconv.Atoi(f[1])
		must(err)
		if first < 0 {
			first = b
		}
		if at < 0 && *split > 0 && b >= *split {
			at = kept
		}
		last = b
		if len(f[3]) != 42 || len(f[4]) != 42 || strings.Trim(f[4][2:], "0") == "" {
			special++
			continue
		}
		if f[3] == f[4] {
			self++
			continue
		}
		var x [8]byte
		binary.LittleEndian.PutUint32(x[:], id(f[3]))
		binary.LittleEndian.PutUint32(x[4:], id(f[4]))
		_, err = wt.Write(x[:])
		must(err)
		kept++
	}
	must(in.Err())
	must(wt.Flush())
	must(wa.Flush())
	s := fmt.Sprintf("blocks %d-%d lines %d kept %d accounts %d; dropped: token lines %d failed %d creations and rewards %d self %d; split block %d at transaction %d\n",
		first, last, lines, kept, len(ids), token, failed, special, self, *split, at)
	must(os.WriteFile(*out+".txt", []byte(s), 0o644))
	fmt.Print(s)
}
