// Package dialect fixes the one Starlark dialect every Craggy script is
// written in. Exec, Check, module loading and the test runner all parse
// through it, so a script that checks clean also compiles when it runs, and a
// module that loads in one place loads in every other.
//
// The dialect is Starlark plus set(), while loops, top-level if/for/while and
// global reassignment: what a notebook-style script written top to bottom
// needs. Recursion stays off; step limits bound everything else.
package dialect

import (
	"container/list"
	"crypto/sha256"
	"sync"

	"go.starlark.net/resolve"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// FileOptions is the Craggy Starlark dialect. Treat it as read-only.
var FileOptions = &syntax.FileOptions{
	Set:             true,
	While:           true,
	TopLevelControl: true,
	GlobalReassign:  true,
}

// Parse parses src as a Starlark file in the Craggy dialect. Syntax errors
// are syntax.Error values carrying their position.
func Parse(filename string, src []byte) (*syntax.File, error) {
	return FileOptions.Parse(filename, src, 0)
}

// Resolve resolves a parsed file's names against the predicate isPredeclared
// and the Starlark universe. It reports every unresolved name as a
// resolve.ErrorList. A file must be resolved at most once.
func Resolve(f *syntax.File, isPredeclared func(name string) bool) error {
	return resolve.File(f, isPredeclared, starlark.Universe.Has)
}

// Compile parses, resolves and compiles src in the dialect against the
// given predeclared names.
//
// Compiled programs are immutable, so equal compilations share one: a host
// that loads the same scripts many times (one load per lab, or per test)
// keeps their bytecode once instead of once per load, and skips the work.
// A program is reused only for the same file name and source, and when
// isPredeclared gives the same answer for every name the resolver asked it
// about the first time.
func Compile(filename string, src []byte, isPredeclared func(name string) bool) (*starlark.Program, error) {
	key := programKey(filename, src)
	if prog := programs.get(key, isPredeclared); prog != nil {
		return prog, nil
	}
	asked := map[string]bool{}
	record := func(name string) bool {
		ok := isPredeclared(name)
		asked[name] = ok
		return ok
	}
	_, prog, err := starlark.SourceProgramOptions(FileOptions, filename, src, record)
	if err != nil {
		return nil, err
	}
	programs.put(key, asked, prog)
	return prog, nil
}

// maxPrograms bounds the shared compilations; the least recently used go
// first. It is far above the number of scripts a host loads.
const maxPrograms = 2048

// maxVariants bounds the compilations kept for one file under different
// predeclared names; the oldest goes first.
const maxVariants = 8

var programs = programCache{entries: map[[32]byte]*list.Element{}, order: list.New()}

type programCache struct {
	mu      sync.Mutex
	entries map[[32]byte]*list.Element // key -> element of order
	order   *list.List                 // most recently used first; values are *programVariants
}

// programVariants are the compilations of one file name and source, one
// per distinct set of predeclared answers.
type programVariants struct {
	key      [32]byte
	variants []compiledProgram
}

type compiledProgram struct {
	asked map[string]bool // the resolver's questions and the answers given
	prog  *starlark.Program
}

func programKey(filename string, src []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte(filename))
	h.Write([]byte{0})
	h.Write(src)
	var k [32]byte
	h.Sum(k[:0])
	return k
}

func (c *programCache) get(key [32]byte, isPredeclared func(string) bool) *starlark.Program {
	c.mu.Lock()
	el, ok := c.entries[key]
	if !ok {
		c.mu.Unlock()
		return nil
	}
	c.order.MoveToFront(el)
	variants := append([]compiledProgram(nil), el.Value.(*programVariants).variants...)
	c.mu.Unlock()
	// Ask outside the lock: isPredeclared is the caller's code.
	for _, v := range variants {
		same := true
		for name, ok := range v.asked {
			if isPredeclared(name) != ok {
				same = false
				break
			}
		}
		if same {
			return v.prog
		}
	}
	return nil
}

func (c *programCache) put(key [32]byte, asked map[string]bool, prog *starlark.Program) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[key]; ok {
		pv := el.Value.(*programVariants)
		pv.variants = append(pv.variants, compiledProgram{asked, prog})
		if len(pv.variants) > maxVariants {
			pv.variants = pv.variants[1:]
		}
		c.order.MoveToFront(el)
		return
	}
	c.entries[key] = c.order.PushFront(&programVariants{key: key, variants: []compiledProgram{{asked, prog}}})
	for c.order.Len() > maxPrograms {
		oldest := c.order.Back()
		c.order.Remove(oldest)
		delete(c.entries, oldest.Value.(*programVariants).key)
	}
}
