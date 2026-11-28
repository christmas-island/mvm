package main

// A trailing comma in a func literal's parameter list must not shift the
// parameters' slots. gofmt removes such commas, so this file is not gofmt'd.

import "fmt"

type P struct{ X, Y int }

func main() {
	f := func(p P,) int { return p.X + p.Y }
	fmt.Println(f(P{1, 2}))
	g := func(a, b int,) int { return a - b }
	fmt.Println(g(5, 3))
	h := func(a int, b string,) (string, int,) { return b, a }
	fmt.Println(h(7, "s"))
	v := func(sep string, xs ...int,) int {
		n := len(sep)
		for _, x := range xs {
			n += x
		}
		return n
	}
	fmt.Println(v("ab", 1, 2, 3))
	c := func(
		a int,
		b int,
	) func() int {
		return func() int { return a*10 + b }
	}
	fmt.Println(c(4, 2)())
}

// Output:
// 3
// 2
// s 7
// 8
// 42
