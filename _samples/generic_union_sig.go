package main

// A generic type whose type parameter has a union constraint, instantiated
// with a type parameter in a generic func's signature (Pair[K] in
// func One[K Ord](k K) Pair[K]), and the func called with inference.

import (
	"cmp"
	"fmt"
)

type Ord interface{ ~int | ~string }

type Pair[K Ord] struct{ K K }

func (p Pair[K]) Is(k K) bool { return p.K == k }

func key[K Ord](p Pair[K]) K { return p.K }

func One[K Ord](k K) []Pair[K] { return []Pair[K]{{k}} }

func Keys[K Ord](ps []Pair[K]) []K {
	var out []K
	for _, p := range ps {
		out = append(out, key(p))
	}
	return out
}

func Index[K Ord](ps []Pair[K]) map[K]Pair[K] {
	m := map[K]Pair[K]{}
	for _, p := range ps {
		m[p.K] = p
	}
	return m
}

type Box[T cmp.Ordered] struct{ V T }

func Wrap[T cmp.Ordered](v T) Box[T] { return Box[T]{v} }

func Bigger[T cmp.Ordered](a, b Box[T]) Box[T] {
	if a.V > b.V {
		return a
	}
	return b
}

type ID int

func main() {
	fmt.Println(One("a"), One(ID(3)))
	ps := append(One(1), One(2)...)
	fmt.Println(Keys(ps), key(Index(ps)[2]), Index(ps)[2].Is(2))
	fmt.Println(Wrap("a"), Bigger[float64](Wrap(1.5), Wrap(2.5)).V)
}

// Output:
// [{a}] [{3}]
// [1 2] 2 true
// {a} 2.5
