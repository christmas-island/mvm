package main

// A package's own func must not be replaced by a same-named constant that one
// of its imports dot-imported from a third package.

import (
	"fmt"

	"example.com/dotsame"
)

func main() {
	var c []string
	dotsame.Operator("+")(&c)
	dotsame.Operator("-")(&c)
	fmt.Println(c, dotsame.IsOperator("x"))
}

// Output:
// [+ -] true
