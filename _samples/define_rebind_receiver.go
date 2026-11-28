package main

// A multi-value := that reuses a value receiver's name assigns the receiver
// (klauspost/compress/zstd's bitReadState: s, v := s.get32BitsFast(n)).

import "fmt"

type state struct{ bits, n int }

func (s state) take(k int) (state, int) {
	s.n += k
	return s, s.bits + s.n
}

func (s state) twice(k int) (state, int) {
	s, a := s.take(k)
	s, b := s.take(k)
	return s, a + b
}

func (s state) later(k int) func() int {
	f := func() int { return s.n }
	s, _ = s.take(k)
	s, v := s.take(k)
	return func() int { return f() + v }
}

func (s state) block(k int) (state, int) {
	if k > 0 {
		s, v := s.take(k) // a new s in the block
		_ = s
		return state{}, v
	}
	return s, 0
}

func (p *state) ptr(k int) (*state, int) {
	p, v := p.next(k)
	return p, v
}

func (p *state) next(k int) (*state, int) {
	return &state{bits: p.bits, n: p.n + k}, p.n + k
}

func main() {
	s0 := state{bits: 10}
	s, v := s0.twice(3)
	fmt.Println(s, v, s0)
	fmt.Println(s0.later(2)())
	fmt.Println(s0.block(4))
	p, w := s0.ptr(5)
	fmt.Println(*p, w, s0)
}

// Output:
// {10 6} 29 {10 0}
// 18
// {0 0} 14
// {10 5} 5 {10 0}
