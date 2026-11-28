// Package parser dot-imports lexer, which binds lexer's names bare.
package parser

import . "example.com/dotsame/lexer"

func IsOperator(k Kind) bool { return k == Operator }
