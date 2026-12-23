package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// Each operator and the one that takes its place.
var swaps = map[token.Token]token.Token{
	token.EQL: token.NEQ, token.NEQ: token.EQL,
	token.LSS: token.LEQ, token.LEQ: token.LSS,
	token.GTR: token.GEQ, token.GEQ: token.GTR,
	token.LAND: token.LOR, token.LOR: token.LAND,
	token.ADD: token.SUB, token.SUB: token.ADD,
	token.ADD_ASSIGN: token.SUB_ASSIGN, token.SUB_ASSIGN: token.ADD_ASSIGN,
	token.INC: token.DEC, token.DEC: token.INC,
}

// mutant is one change to one file.
type mutant struct {
	pkg, file, function string
	before, after       string // the changed line. Not its number, which moves
	source              []byte // the whole file with the change
}

func (m mutant) String() string {
	return fmt.Sprintf("%s %s:%s %s becomes %s", m.pkg, m.file, m.function, m.before, m.after)
}

// readMutants gives the mutants of every file of the package but its tests.
func readMutants(root, pkg string) ([]mutant, error) {
	paths, err := filepath.Glob(filepath.Join(root, pkg, "*.go"))
	if err != nil {
		return nil, fmt.Errorf("list the files of %s: %w", pkg, err)
	}
	var mutants []mutant
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read a file of %s: %w", pkg, err)
		}
		mutants = append(mutants, mutantsOf(pkg, filepath.Base(path), source)...)
	}
	if len(mutants) == 0 {
		return nil, fmt.Errorf("no mutant in %s: is that the right directory?", pkg)
	}
	return mutants, nil
}

// finder collects the mutants of one file.
type finder struct {
	pkg, file, function string
	files               *token.FileSet
	source              []byte
	mutants             []mutant
}

// mutantsOf gives one mutant for each place in the file that can be changed. A
// file that does not parse gives none, but its tests have failed before this.
func mutantsOf(pkg, file string, source []byte) []mutant {
	f := finder{pkg: pkg, file: file, files: token.NewFileSet(), source: source}
	parsed, err := parser.ParseFile(f.files, file, source, 0)
	if err != nil {
		return nil
	}
	for _, decl := range parsed.Decls {
		f.function = "top" // a variable or constant outside any function
		var results *ast.FieldList
		if d, ok := decl.(*ast.FuncDecl); ok {
			f.function, results = d.Name.Name, d.Type.Results
		}
		f.walk(decl, results)
	}
	return f.mutants
}

// walk looks for places to change. results are those of the function around.
func (f *finder) walk(root ast.Node, results *ast.FieldList) {
	ast.Inspect(root, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncLit:
			f.walk(n.Body, n.Type.Results)
			return false
		case *ast.BinaryExpr:
			f.swap(n.OpPos, n.Op)
		case *ast.AssignStmt:
			f.swap(n.TokPos, n.Tok)
		case *ast.IncDecStmt:
			f.swap(n.TokPos, n.Tok)
		case *ast.UnaryExpr:
			if n.Op == token.NOT {
				f.put(n.OpPos, 1, "")
			}
		case *ast.Ident:
			if n.Name == "true" {
				f.put(n.Pos(), 4, "false")
			} else if n.Name == "false" {
				f.put(n.Pos(), 5, "true")
			}
		case *ast.IfStmt:
			// Before a bare return another one would change nothing.
			if !startsWithBareReturn(n.Body) {
				f.put(n.Body.Lbrace, 1, "{ return"+f.zeros(results)+";")
			}
		}
		return true
	})
}

func (f *finder) swap(pos token.Pos, op token.Token) {
	if other, ok := swaps[op]; ok {
		f.put(pos, len(op.String()), other.String())
	}
}

// put adds the mutant in which the length bytes at pos become text.
func (f *finder) put(pos token.Pos, length int, text string) {
	from := f.files.Position(pos).Offset
	to := from + length
	start := bytes.LastIndexByte(f.source[:from], '\n') + 1
	rest, _, _ := bytes.Cut(f.source[to:], []byte("\n"))
	line := func(middle string) string {
		return strings.TrimSpace(string(f.source[start:from]) + middle + string(rest))
	}
	f.mutants = append(f.mutants, mutant{
		pkg: f.pkg, file: f.file, function: f.function,
		before: line(string(f.source[from:to])), after: line(text),
		source: []byte(string(f.source[:from]) + text + string(f.source[to:])),
	})
}

func startsWithBareReturn(body *ast.BlockStmt) bool {
	if len(body.List) == 0 {
		return false
	}
	first, ok := body.List[0].(*ast.ReturnStmt)
	return ok && len(first.Results) == 0
}

// zeros is what a return must give in a function with these results: for results
// without names the zero value of each type, written *new(T), which fits any type.
// With names, or with no results, a bare return compiles.
func (f *finder) zeros(results *ast.FieldList) string {
	if results == nil || len(results.List) == 0 || len(results.List[0].Names) > 0 {
		return ""
	}
	var values []string
	for _, r := range results.List {
		from, to := f.files.Position(r.Type.Pos()).Offset, f.files.Position(r.Type.End()).Offset
		values = append(values, "*new("+string(f.source[from:to])+")")
	}
	return " " + strings.Join(values, ", ")
}
