package main

// A select receive case with `=` assigns to any assignable operands (the
// klauspost/compress/zstd decoder receives into a field), evaluates them only
// when the case is chosen, and leaves them alone when another case is.

import "fmt"

type state struct {
	out  int
	done bool
}

type dec struct{ cur state }

func main() {
	ch := make(chan int, 1)
	d := &dec{}
	var ok bool
	ch <- 7
	select {
	case d.cur.out, ok = <-ch:
	}
	fmt.Println(d.cur.out, ok)

	close(ch)
	select {
	case d.cur.out, d.cur.done = <-ch:
	}
	fmt.Println(d.cur.out, d.cur.done)

	a := []int{1, 2, 3}
	m := map[string]int{}
	p := new(int)
	cs := make(chan int, 3)
	cs <- 10
	cs <- 20
	cs <- 30
	i := 0
	next := func() int { i++; return i }
	select {
	case a[next()] = <-cs:
	}
	select {
	case m["k"] = <-cs:
	}
	select {
	case *p, _ = <-cs:
	}
	fmt.Println(a, m, *p, i)

	// Not chosen: the targets keep their values and are not evaluated.
	x, y := 5, true
	never := make(chan int)
	select {
	case x, y = <-never:
	case a[next()] = <-never:
	default:
	}
	fmt.Println(x, y, i)

	// Assigning to an interface-typed variable and to existing locals.
	var v any = "s"
	ci := make(chan int, 1)
	ci <- 3
	select {
	case v = <-ci:
		fmt.Printf("%v %T\n", v, v)
	}
	sum := 0
	for range 2 {
		ci <- 4
		select {
		case x = <-ci:
			sum += x
		}
	}
	fmt.Println(sum, x)
}

// Output:
// 7 true
// 0 false
// [1 10 3] map[k:20] 30 1
// 5 true 1
// 3 int
// 8 4
