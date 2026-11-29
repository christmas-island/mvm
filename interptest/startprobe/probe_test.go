//go:build !wasm

// Package startprobe measures what the first interpreter of a process costs:
// the time until it is ready, the heap it leaves, and the run time of a tiny
// program and of one that imports many standard packages.
// Every sample is a process of its own, a re-execution of the test binary.
//
// The report is opt-in:
//
//	MVM_STARTPROBE=1 go test ./interptest/startprobe -run TestStartProbe -v
//
// MVM_STARTPROBE_N sets the samples per workload (default 15).
package startprobe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mvm-sh/mvm/interp"
	"github.com/mvm-sh/mvm/lang/golang"
	"github.com/mvm-sh/mvm/modfs"
	"github.com/mvm-sh/mvm/stdlib"
	_ "github.com/mvm-sh/mvm/stdlib/all"
	"github.com/mvm-sh/mvm/stdlib/stdmod"
)

const childEnv = "MVM_STARTPROBE_CHILD"

func TestMain(m *testing.M) {
	if name := os.Getenv(childEnv); name != "" {
		if err := child(name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

type workload struct {
	src  string
	want string
	skip []string // packages interpreted from source instead of bridged
}

const tinySrc = `package main
import "fmt"
func main() { fmt.Println("hello") }
`

// fewSrc imports packages that have no bridge, only source.
const fewSrc = `package main
import (
	"fmt"
	"log"
	"maps"
	"slices"
)
func main() {
	log.SetFlags(0)
	m := map[string]int{"hello": 1}
	fmt.Println(slices.Sorted(maps.Keys(m))[0])
}
`

// packages are standard packages that the embedded archive has the source of
// and that also load from it when their bridges are skipped.
var packages = strings.Fields(`
	archive/tar archive/zip bufio bytes compress/bzip2 compress/flate
	compress/gzip compress/lzw compress/zlib container/heap container/list
	container/ring context database/sql database/sql/driver encoding
	encoding/ascii85 encoding/asn1 encoding/base32 encoding/base64
	encoding/binary encoding/csv encoding/gob encoding/hex encoding/json
	encoding/pem encoding/xml errors flag fmt go/ast go/build/constraint
	go/constant go/doc go/doc/comment go/format go/parser go/printer go/scanner
	go/token go/types go/version html image image/color image/color/palette
	image/draw image/gif image/jpeg image/png index/suffixarray io io/fs
	io/ioutil log/slog mime mime/quotedprintable net/http/httptrace net/mail
	net/netip net/textproto net/url path regexp regexp/syntax sort strconv
	strings testing/fstest testing/iotest text/scanner text/tabwriter
	text/template text/template/parse unicode unicode/utf16 unicode/utf8
`)

func importAllSrc() string {
	var b strings.Builder
	b.WriteString("package main\nimport (\n")
	for _, p := range packages {
		if p != "fmt" {
			fmt.Fprintf(&b, "\t_ %q\n", p)
		}
	}
	b.WriteString("\t\"fmt\"\n)\nfunc main() { fmt.Println(\"hello\") }\n")
	return b.String()
}

func workloads() map[string]*workload {
	return map[string]*workload{
		"none":    {},
		"tiny":    {src: tinySrc, want: "hello\n"},
		"few":     {src: fewSrc, want: "hello\n"},
		"bridged": {src: importAllSrc(), want: "hello\n"},
		"source":  {src: importAllSrc(), want: "hello\n", skip: packages},
	}
}

// sample is what a child reports.
type sample struct {
	First, Second, Run, Rerun time.Duration
	InuseStart                uint64 // HeapInuse after the first interpreter
	Sys, Alloc                uint64 // memory from the OS, total bytes allocated
	HeapEnd                   uint64 // live bytes after a GC
	MaxRSS                    uint64
	Files, Bytes              int64 // source decompressed
}

func run(w *workload) error {
	var stdout, stderr bytes.Buffer
	i := interp.NewInterpreter(golang.GoSpec)
	defer i.Close()
	i.ImportPackageValues(stdlib.Values)
	i.ImportPackageConsts(stdlib.ConstValues)
	if w.skip != nil {
		i.SkipBridges(w.skip...)
	}
	i.SetIO(os.Stdin, &stdout, &stderr)
	if _, err := i.Eval("prog.go", w.src); err != nil {
		return fmt.Errorf("%w\nstderr: %s", err, stderr.String())
	}
	if got := stdout.String(); got != w.want {
		return fmt.Errorf("got %q, want %q", got, w.want)
	}
	return nil
}

func newInterp() *interp.Interp {
	i := interp.NewInterpreter(golang.GoSpec)
	i.ImportPackageValues(stdlib.Values)
	return i
}

func child(name string) error {
	var s sample
	var ms runtime.MemStats
	start := time.Now()
	w := workloads()[name]
	switch {
	case name == "concurrent":
		w = workloads()["few"]
		ready := make(chan struct{})
		errs := make([]error, 8)
		var wg sync.WaitGroup
		for n := range errs {
			wg.Go(func() {
				<-ready
				errs[n] = run(w)
			})
		}
		close(ready)
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			return err
		}
	case w == nil:
		return fmt.Errorf("no workload %q", name)
	case w.src == "":
		first := newInterp()
		s.First = time.Since(start)
		runtime.ReadMemStats(&ms)
		s.InuseStart = ms.HeapInuse
		start = time.Now()
		second := newInterp()
		s.Second = time.Since(start)
		defer runtime.KeepAlive(first)
		defer runtime.KeepAlive(second)
	default:
		if err := run(w); err != nil {
			return err
		}
		s.Run = time.Since(start)
		start = time.Now()
		if err := run(w); err != nil {
			return err
		}
		s.Rerun = time.Since(start)
	}
	runtime.ReadMemStats(&ms)
	s.Sys, s.Alloc = ms.Sys, ms.TotalAlloc
	st := stdmod.DefaultRemoteFS().(*modfs.FS).InflateStats()
	s.Files, s.Bytes = st.Files, st.Bytes
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&ms)
	s.HeapEnd = ms.HeapAlloc
	return json.NewEncoder(os.Stdout).Encode(&s)
}

func spawn(t *testing.T, name string) sample {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), childEnv+"="+name)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var s sample
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatalf("%s: %v in %q", name, err, out)
	}
	s.MaxRSS = maxRSS(cmd.ProcessState)
	return s
}

// spread formats the median and the range of one field over samples.
func spread(samples []sample, unit float64, field func(*sample) float64) string {
	v := make([]float64, len(samples))
	for i := range samples {
		v[i] = field(&samples[i]) / unit
	}
	slices.Sort(v)
	return fmt.Sprintf("%.2f (%.2f-%.2f)", v[len(v)/2], v[0], v[len(v)-1])
}

// Starting an interpreter reads the archive's index only, and a program that
// needs a few packages from source decompresses just those.
func TestStartIsLazy(t *testing.T) {
	const mib = 1 << 20
	for _, c := range []struct {
		name     string
		maxFiles int64
		maxBytes int64
		maxAlloc uint64
	}{
		// Decompressing everything is 926 files and 10.1 MiB, and takes
		// the 5 MiB allocated at the start to 17.
		{"none", 0, 0, 12 * mib},
		{"tiny", 0, 0, 12 * mib},
		{"few", 60, mib, 32 * mib},
	} {
		s := spawn(t, c.name)
		if s.Files > c.maxFiles || s.Bytes > c.maxBytes {
			t.Errorf("%s: decompressed %d files, %d bytes, want <= %d and %d",
				c.name, s.Files, s.Bytes, c.maxFiles, c.maxBytes)
		}
		if s.Alloc > c.maxAlloc {
			t.Errorf("%s: allocated %d bytes, want <= %d", c.name, s.Alloc, c.maxAlloc)
		}
		t.Logf("%s: %d files, %d bytes decompressed, %d allocated", c.name, s.Files, s.Bytes, s.Alloc)
	}
}

// Interpreters may be the process's first at the same time.
// Run with -race, which the child inherits.
func TestConcurrentStart(t *testing.T) {
	s := spawn(t, "concurrent")
	one := spawn(t, "few")
	if s.Files != one.Files || s.Bytes != one.Bytes || s.Files == 0 {
		t.Errorf("decompressed %d files, %d bytes; one interpreter needs %d, %d",
			s.Files, s.Bytes, one.Files, one.Bytes)
	}
}

func TestStartProbe(t *testing.T) {
	if os.Getenv("MVM_STARTPROBE") == "" {
		t.Skip("set MVM_STARTPROBE=1 to measure")
	}
	n := 15
	if v, err := strconv.Atoi(os.Getenv("MVM_STARTPROBE_N")); err == nil && v > 0 {
		n = v
	}
	const mib = 1 << 20
	dur := func(f func(*sample) time.Duration) func(*sample) float64 {
		return func(s *sample) float64 { return float64(f(s)) }
	}
	for _, name := range []string{"none", "tiny", "few", "bridged", "source"} {
		samples := make([]sample, n)
		for i := range samples {
			samples[i] = spawn(t, name)
		}
		ms := float64(time.Millisecond)
		if name == "none" {
			t.Logf("%s: first interpreter %s ms", name, spread(samples, ms, dur(func(s *sample) time.Duration { return s.First })))
			t.Logf("%s: second interpreter %s ms", name, spread(samples, ms, dur(func(s *sample) time.Duration { return s.Second })))
			t.Logf("%s: HeapInuse after the first %s MiB", name, spread(samples, mib, func(s *sample) float64 { return float64(s.InuseStart) }))
		} else {
			t.Logf("%s: start and run %s ms", name, spread(samples, ms, dur(func(s *sample) time.Duration { return s.Run })))
			t.Logf("%s: again in the same process %s ms", name, spread(samples, ms, dur(func(s *sample) time.Duration { return s.Rerun })))
		}
		t.Logf("%s: live heap at the end %s MiB", name, spread(samples, mib, func(s *sample) float64 { return float64(s.HeapEnd) }))
		t.Logf("%s: allocated %s MiB", name, spread(samples, mib, func(s *sample) float64 { return float64(s.Alloc) }))
		t.Logf("%s: Sys %s MiB", name, spread(samples, mib, func(s *sample) float64 { return float64(s.Sys) }))
		t.Logf("%s: decompressed %s MiB", name, spread(samples, mib, func(s *sample) float64 { return float64(s.Bytes) }))
		t.Logf("%s: peak RSS %s MiB", name, spread(samples, mib, func(s *sample) float64 { return float64(s.MaxRSS) }))
	}
}
