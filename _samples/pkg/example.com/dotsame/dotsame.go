// Package dotsame declares Operator, a name its import parser has dot-imported
// from lexer (the shape of expr-lang/expr's Operator option and its lexer).
package dotsame

import "example.com/dotsame/parser"

type Option func(c *[]string)

func Operator(op string) Option {
	return func(c *[]string) { *c = append(*c, op) }
}

func IsOperator(s string) bool { return parser.IsOperator("Operator") && s != "" }
