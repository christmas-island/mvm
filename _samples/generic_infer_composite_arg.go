package main

// Inferring a generic call's type arguments from a nested call whose own
// argument is a composite literal: slices.Sorted(maps.Keys(map[K]V{...})).

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

type P struct{ X, Y int }

func first[T any](s []T) T { return s[0] }

func wrap(ps []P) []P { return ps }

func pair[K comparable, V any](k K, v V) map[K]V { return map[K]V{k: v} }

func main() {
	fmt.Println(slices.Sorted(maps.Keys(map[string]int{"b": 1, "a": 2})))
	fmt.Println(slices.Sorted(maps.Values(map[string]int{"b": 1, "a": 2})))
	fmt.Println(first(wrap([]P{{1, 2}, {X: 3}})))
	fmt.Println(first(strings.Fields(strings.Join([]string{"x y", "z"}, " "))))
	fmt.Println(slices.Collect(maps.Keys(pair(P{1, 2}, []int{3}))))
	fmt.Println(slices.Max(append([]int{4, 9}, 1)))
}

// Output:
// [a b]
// [1 2]
// {1 2}
// x
// [{1 2}]
// 9
