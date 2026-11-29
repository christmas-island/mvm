package main

import (
	"fmt"
	"io"
	"iter"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// try runs f on its own goroutine and reports what it did.
func try(name string, f func()) {
	var log []string
	done := make(chan bool)
	go func() {
		defer close(done)
		defer func() { log = append(log, fmt.Sprint("recover=", recover())) }()
		f()
		log = append(log, "returned")
	}()
	<-done
	fmt.Println(name, strings.Join(log, " "))
}

type reader struct{ n int }

func (r *reader) Read(p []byte) (int, error) { r.n++; runtime.Goexit(); return r.n, nil }

type quiet struct{ n int }

func (q quiet) String() string { defer fmt.Println("String deferred"); exit(); return "x" }

func (q quiet) run() { _ = q.String() }

type wrap struct{ fmt.Stringer }

func exit() { runtime.Goexit() }

func helper() {
	defer func() { fmt.Println("helper", recover()) }()
	panic("h")
}

func seq(yield func(int) bool) {
	defer fmt.Println("seq deferred")
	if yield(1) {
		runtime.Goexit()
	}
}

func main() {
	try("func value", func() {
		xs := []int{3, 1, 2}
		defer fmt.Println("deferred")
		sort.Slice(xs, func(i, j int) bool { runtime.Goexit(); return true })
	})
	try("method", func() { defer fmt.Println("deferred"); io.ReadAll(&reader{}) })
	try("stringer", func() { fmt.Println(quiet{}) })
	try("embedded", func() { fmt.Println(wrap{quiet{}}) })
	try("method value", func() { new(sync.Once).Do(quiet{}.run) })
	try("nested", func() {
		defer fmt.Println("outer deferred")
		var once sync.Once
		once.Do(func() {
			defer fmt.Println("inner deferred")
			strings.Map(func(r rune) rune { exit(); return r }, "abc")
			fmt.Println("unreachable")
		})
	})
	try("result", func() {
		f := func(s string) (n int) {
			n = 42
			defer func() { n++ }()
			strings.IndexFunc(s, func(rune) bool { n = 7; exit(); return true })
			return n
		}
		fmt.Println("unreachable", f("abc"))
	})
	try("variable", func() { f := runtime.Goexit; f() })
	try("native caller", func() { new(sync.Once).Do(runtime.Goexit) })
	try("defer Goexit", func() { defer fmt.Println("d1"); defer runtime.Goexit(); defer fmt.Println("d2") })
	try("defer callback", func() {
		defer fmt.Println("d1")
		defer new(sync.Once).Do(func() { exit() })
		panic("p")
	})
	try("Goexit in panic", func() {
		defer func() { fmt.Println("recover", recover()) }()
		defer func() { runtime.Goexit() }()
		panic("p")
	})
	try("callback Goexit in panic", func() {
		defer func() { fmt.Println("recover", recover()) }()
		defer func() { new(sync.Once).Do(func() { runtime.Goexit() }) }()
		panic("p")
	})
	try("panic in Goexit", func() {
		defer func() { fmt.Println("recover", recover()) }()
		defer func() { panic("p") }()
		runtime.Goexit()
	})
	try("panic in callback Goexit", func() {
		defer func() { fmt.Println("recover", recover()) }()
		new(sync.Once).Do(func() {
			defer func() { panic("p") }()
			runtime.Goexit()
		})
		fmt.Println("unreachable")
	})
	try("panic recovered in deferred call", func() {
		defer func() { helper(); fmt.Println("after helper") }()
		exit()
	})
	try("callback in deferred call", func() {
		defer func() {
			fmt.Println(strings.Map(func(r rune) rune { return r + 1 }, "abc"))
			fmt.Println(sort.SearchInts([]int{1, 2, 3}, 2))
		}()
		exit()
	})
	try("second Goexit in deferred call", func() {
		defer fmt.Println("d1")
		defer func() { defer fmt.Println("d2"); exit() }()
		exit()
	})
	try("iterator", func() {
		defer fmt.Println("deferred")
		for i := range seq {
			fmt.Println(i)
		}
	})
	try("loop body", func() {
		defer fmt.Println("deferred")
		for range iter.Seq[int](func(yield func(int) bool) { defer fmt.Println("seq"); yield(1) }) {
			exit()
		}
	})
	try("plain", func() { fmt.Println(strings.Map(func(r rune) rune { return r }, "ok")) })
	go new(sync.Once).Do(func() { exit() })
	var wg sync.WaitGroup
	wg.Go(func() { exit() })
	wg.Wait()
	fmt.Println("done")
}

// Output:
// deferred
// func value recover=<nil>
// deferred
// method recover=<nil>
// String deferred
// stringer recover=<nil>
// String deferred
// embedded recover=<nil>
// String deferred
// method value recover=<nil>
// inner deferred
// outer deferred
// nested recover=<nil>
// result recover=<nil>
// variable recover=<nil>
// native caller recover=<nil>
// d2
// d1
// defer Goexit recover=<nil>
// d1
// defer callback recover=<nil>
// recover <nil>
// Goexit in panic recover=<nil>
// recover <nil>
// callback Goexit in panic recover=<nil>
// recover p
// panic in Goexit recover=<nil>
// recover p
// panic in callback Goexit recover=<nil>
// helper h
// after helper
// panic recovered in deferred call recover=<nil>
// bcd
// 1
// callback in deferred call recover=<nil>
// d2
// d1
// second Goexit in deferred call recover=<nil>
// 1
// seq deferred
// deferred
// iterator recover=<nil>
// seq
// deferred
// loop body recover=<nil>
// ok
// plain returned recover=<nil>
// done
