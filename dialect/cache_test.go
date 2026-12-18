package dialect

import (
	"testing"

	"go.starlark.net/starlark"
)

func set(names ...string) func(string) bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return func(n string) bool { return m[n] }
}

// The same file compiled against the same names shares one program; a
// change to the source, the file name or a name the file uses does not.
func TestCompileSharesEqualCompilations(t *testing.T) {
	src := []byte("def f():\n    return helper(1)\nx = f\n")
	a, err := Compile("cache_a.star", src, set("helper"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := Compile("cache_a.star", src, set("helper", "unused"))
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("an equal compilation was not shared (a name the file never uses must not matter)")
	}
	if c, _ := Compile("cache_b.star", src, set("helper")); c == a {
		t.Fatal("a different file name shared the program")
	}
	if c, _ := Compile("cache_a.star", append([]byte("y = 1\n"), src...), set("helper")); c == a {
		t.Fatal("a different source shared the program")
	}
	// Without helper predeclared the file does not resolve: no stale reuse.
	if _, err := Compile("cache_a.star", src, set()); err == nil {
		t.Fatal("a cached program was reused although a name it uses is no longer predeclared")
	}
}

// A shared program runs independently for every caller.
func TestSharedProgramRunsPerCaller(t *testing.T) {
	src := []byte("out = [base]\nout.append(1)\n")
	run := func(base int) starlark.Value {
		prog, err := Compile("cache_run.star", src, set("base"))
		if err != nil {
			t.Fatal(err)
		}
		g, err := prog.Init(&starlark.Thread{}, starlark.StringDict{"base": starlark.MakeInt(base)})
		if err != nil {
			t.Fatal(err)
		}
		return g["out"]
	}
	if a, b := run(1).String(), run(2).String(); a != "[1, 1]" || b != "[2, 1]" {
		t.Fatalf("runs shared state: %s, %s", a, b)
	}
}

// Universe names compile whether or not they are predeclared, so each
// subset of them gives a distinct but valid compilation.
func TestProgramCacheIsBounded(t *testing.T) {
	universe := []string{"len", "str", "int", "bool"}
	src := []byte("x = [len, str, int, bool]\n")
	for i := 0; i < 1<<len(universe); i++ {
		var names []string
		for j, n := range universe {
			if i&(1<<j) != 0 {
				names = append(names, n)
			}
		}
		if _, err := Compile("cache_bound.star", src, set(names...)); err != nil {
			t.Fatal(err)
		}
	}
	key := programKey("cache_bound.star", src)
	programs.mu.Lock()
	n := len(programs.entries[key].Value.(*programVariants).variants)
	programs.mu.Unlock()
	if n != maxVariants {
		t.Fatalf("%d variants kept, want %d", n, maxVariants)
	}
}

func BenchmarkCompileShared(b *testing.B) {
	src := []byte("def f(x):\n    return [i * x for i in range(10)]\ny = f(2)\n")
	for b.Loop() {
		Compile("bench.star", src, set())
	}
}
