package main

// A panic in a range-over-func iterator propagates out of the loop and an
// interpreted recover() catches it: before or after a yield, after the loop
// body broke or returned, from a Seq2, from a nested loop, and in the
// function that holds the loop. A return out of the loop ends the iterator
// before the function's deferred calls run.

import (
	"errors"
	"fmt"
	"slices"
)

func before(yield func(int) bool) { panic("before yield") }

func after(yield func(int) bool) {
	yield(1)
	panic("after yield")
}

func afterStop(yield func(int) bool) {
	if !yield(1) {
		panic("after stop")
	}
}

func pairs(yield func(string, int) bool) {
	yield("a", 1)
	var m map[string]int
	m["x"] = 1
}

func errIter(yield func(int) bool) {
	yield(5)
	panic(errors.New("boom"))
}

func done(yield func(int) bool) {
	defer fmt.Println("iterator done")
	if yield(1) {
		yield(2)
	}
}

func try(name string, f func()) {
	defer func() { fmt.Println(name, "recovered:", recover()) }()
	f()
}

func sameFrame() (out string) {
	defer func() {
		if e := recover(); e != nil {
			out = fmt.Sprint("same frame: ", e)
		}
	}()
	n := 0
	for v := range errIter {
		n += v
	}
	return "not reached"
}

func earlyReturn() int {
	for v := range afterStop {
		return v
	}
	return 0
}

func order() int {
	defer fmt.Println("order defer")
	for v := range done {
		return v
	}
	return 0
}

func main() {
	try("before", func() {
		for range before {
		}
	})
	try("after", func() {
		for range after {
		}
	})
	try("break", func() {
		for range afterStop {
			break
		}
		fmt.Println("not reached")
	})
	try("return", func() { fmt.Println(earlyReturn()) })
	try("seq2", func() {
		for k, v := range pairs {
			fmt.Println("got", k, v)
		}
	})
	try("nested", func() {
		for i := range slices.Values([]int{1, 2}) {
			for range errIter {
				fmt.Println("outer", i)
			}
		}
	})
	try("body", func() {
		for v := range done {
			panic(v)
		}
	})
	fmt.Println(sameFrame())
	fmt.Println(order())
	try("repanic", func() {
		defer func() { panic(fmt.Sprint("again: ", recover())) }()
		for range errIter {
		}
	})
	n := 0
	for v := range done {
		n += v
	}
	fmt.Println("still ranging", n)
}

// Output:
// before recovered: before yield
// after recovered: after yield
// break recovered: after stop
// return recovered: after stop
// got a 1
// seq2 recovered: assignment to entry in nil map
// outer 1
// nested recovered: boom
// iterator done
// body recovered: 1
// same frame: boom
// iterator done
// order defer
// 1
// repanic recovered: again: boom
// iterator done
// still ranging 3
