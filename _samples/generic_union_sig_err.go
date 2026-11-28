package main

// The concrete type argument of a generic func whose signature instantiates a
// union-constrained generic type is still checked against the constraint.

import "fmt"

type Ord interface{ ~int | ~string }

type Pair[K Ord] struct{ K K }

func One[K Ord](k K) Pair[K] { return Pair[K]{k} }

func main() { fmt.Println(One(1.5)) }

// Error:
// type float64 does not satisfy constraint
