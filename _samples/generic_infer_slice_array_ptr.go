package main

// Inferring a generic call's type arguments from a slice of, or an element
// of, a pointer to an array (klauspost/compress/zstd: slices.Max(hist[:n]),
// hist a *[256]uint32).

import (
	"cmp"
	"fmt"
	"slices"
)

type hist struct{ count [4]uint32 }

func sum[S ~[]E, E ~uint32 | ~int](s S) E {
	var t E
	for _, v := range s {
		t += v
	}
	return t
}

func id[T any](v T) T { return v }

func main() {
	a := &[4]uint32{3, 9, 1, 2}
	fmt.Println(slices.Max(a[:3]), slices.Min(a[1:]), sum(a[:]))
	h := &hist{count: [4]uint32{5, 6, 7, 8}}
	p := &h.count
	fmt.Println(slices.Max(p[1:3:4]), slices.Index(p[:], 7))
	fmt.Printf("%T\n", slices.Clone(a[:2]))
	fmt.Printf("%T %v\n", id(p[2]), cmp.Compare(a[0], p[0]))
}

// Output:
// 9 1 15
// 7 2
// []uint32
// uint32 -1
