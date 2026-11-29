package interptest

import (
	"bytes"
	"os"
	"reflect"
	"testing"

	"github.com/mvm-sh/mvm/interp"
	"github.com/mvm-sh/mvm/lang/golang"
	"github.com/mvm-sh/mvm/stdlib"
)

// nvOpt is a named func type used as the element of a native variadic func,
// the functional-options pattern (golang.org/x/text/cases.Title(tag, opts...)).
type nvOpt func(int) int

func nvApply(base int, opts ...nvOpt) int {
	for _, f := range opts {
		base = f(base)
	}
	return base
}

// A native variadic func whose element type is a func type got its packed
// variadic slice wrapped as a single func argument, so reflect's CallSlice
// failed ("CallSlice using nvOpt as type []nvOpt"), with or without arguments.
func TestNativeVariadicFuncElem(t *testing.T) {
	src := `package main

import (
	"fmt"
	"nat"
)

func double(i int) int { return i * 2 }

func main() {
	fmt.Println(nat.Apply(3))
	fmt.Println(nat.Apply(3, double, func(i int) int { return i + 1 }))
	fmt.Println(nat.Apply(3, nat.Opt(double)))
	opts := []nat.Opt{double, double}
	fmt.Println(nat.Apply(1, opts...))
	defer func() { fmt.Println("deferred", nat.Apply(5, double)) }()
	defer nat.Apply(5, func(i int) int { fmt.Println("defer arg", i); return i })
}
`
	var stdout, stderr bytes.Buffer
	i := interp.NewInterpreter(golang.GoSpec)
	releaseAtEnd(t, i)
	i.ImportPackageValues(stdlib.Values)
	i.ImportPackageValues(map[string]map[string]reflect.Value{"nat": {
		"Opt":   reflect.ValueOf((*nvOpt)(nil)),
		"Apply": reflect.ValueOf(nvApply),
	}})
	i.SetIO(os.Stdin, &stdout, &stderr)
	if _, err := i.Eval("m.go", src); err != nil {
		t.Fatalf("Eval: %v\nstderr: %s", err, stderr.String())
	}
	want := "3\n7\n6\n4\ndefer arg 5\ndeferred 10\n"
	if got := stdout.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
