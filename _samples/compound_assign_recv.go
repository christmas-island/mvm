package main

// A compound assignment whose right operand is a receive (s += <-ch) is an
// assignment, not a send statement.

import "fmt"

type T struct{ n int }

func main() {
	cs := make(chan string, 3)
	cs <- "a"
	cs <- "b"
	cs <- "c"
	s := "x"
	s += <-cs
	s += <-cs + "!"
	m := map[string]string{"k": "m"}
	m["k"] += <-cs

	ci := make(chan int, 8)
	for _, v := range []int{3, 4, 5, 2, 1, 6} {
		ci <- v
	}
	n := 2
	n *= <-ci
	t := &T{n: 10}
	t.n -= <-ci
	a := []int{1, 1}
	a[1] <<= <-ci
	p := &n
	*p += <-ci
	ch2 := make(chan int, 1)
	ch2 <- <-ci
	close(ci)
	n += <-ci
	fmt.Println(s, m["k"], n, t.n, a, <-ch2)
}

// Output:
// xab! mc 14 6 [1 32] 1
