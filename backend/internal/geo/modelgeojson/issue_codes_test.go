package modelgeojson

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// codeScan reads the codes a ValidationIssue can carry out of the package's
// source. It starts at every ValidationIssue literal and follows its Code back
// to string constants: through the parameters of the function the literal is
// in to that function's calls, through `+`, and through a field to the
// literals that set it. An expression it cannot follow is an error rather than
// a gap, so a code spelled a new way fails the test instead of escaping it.
//
// What it cannot see: a ValidationIssue built outside this package, and a
// function reached through a variable rather than called by name.
type codeScan struct {
	functions []*ast.FuncDecl
	constants map[string]ast.Expr
	// fields holds, by field name, the values keyed composite literals set.
	fields map[string][]ast.Expr
	// calls holds the calls of each function or method, by its name.
	calls map[string][]callSite
}

type callSite struct {
	in   *ast.FuncDecl
	call *ast.CallExpr
}

// issueCodesInSource is every code the package can report, sorted.
func issueCodesInSource(t *testing.T) []string {
	t.Helper()

	scan := newCodeScan(t)
	codes := make(map[string]struct{})

	for _, fn := range scan.functions {
		ast.Inspect(fn, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.AssignStmt:
				for _, target := range n.Lhs {
					if selector, ok := target.(*ast.SelectorExpr); ok && selector.Sel.Name == "Code" {
						t.Errorf("%s assigns a Code; set it in the ValidationIssue literal, where this scan reads it", fn.Name.Name)
					}
				}
			case *ast.CompositeLit:
				list, isList := n.Type.(*ast.ArrayType)
				if isList && len(n.Elts) > 0 {
					if element, ok := list.Elt.(*ast.Ident); ok && element.Name == "ValidationIssue" {
						t.Errorf("%s lists ValidationIssue literals without their type, which this scan does not read", fn.Name.Name)
					}
				}

				name, ok := n.Type.(*ast.Ident)
				if !ok || name.Name != "ValidationIssue" {
					return true
				}

				values, err := scan.strings(literalField(n, "Code"), fn, 0)
				if err != nil {
					t.Errorf("the Code of a ValidationIssue in %s: %v", fn.Name.Name, err)
				}

				for _, value := range values {
					codes[value] = struct{}{}
				}
			}

			return true
		})
	}

	if len(codes) == 0 {
		t.Fatal("the scan found no ValidationIssue literal; has the type been renamed?")
	}

	return slices.Sorted(maps.Keys(codes))
}

func newCodeScan(t *testing.T) codeScan {
	t.Helper()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("list the package: %v", err)
	}

	scan := codeScan{
		constants: make(map[string]ast.Expr),
		fields:    make(map[string][]ast.Expr),
		calls:     make(map[string][]callSite),
	}

	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}

		for _, decl := range file.Decls {
			scan.add(decl)
		}
	}

	return scan
}

func (s *codeScan) add(decl ast.Decl) {
	fn, _ := decl.(*ast.FuncDecl)
	if fn != nil {
		s.functions = append(s.functions, fn)
	}

	if group, ok := decl.(*ast.GenDecl); ok && group.Tok == token.CONST {
		for _, spec := range group.Specs {
			if values, ok := spec.(*ast.ValueSpec); ok && len(values.Values) == len(values.Names) {
				for i, name := range values.Names {
					s.constants[name.Name] = values.Values[i]
				}
			}
		}
	}

	ast.Inspect(decl, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.CallExpr:
			switch callee := n.Fun.(type) {
			case *ast.Ident:
				s.calls[callee.Name] = append(s.calls[callee.Name], callSite{in: fn, call: n})
			case *ast.SelectorExpr:
				s.calls[callee.Sel.Name] = append(s.calls[callee.Sel.Name], callSite{in: fn, call: n})
			}
		case *ast.CompositeLit:
			for _, element := range n.Elts {
				if pair, ok := element.(*ast.KeyValueExpr); ok {
					if key, ok := pair.Key.(*ast.Ident); ok {
						s.fields[key.Name] = append(s.fields[key.Name], pair.Value)
					}
				}
			}
		}

		return true
	})
}

// strings is every value expr can have inside fn.
func (s *codeScan) strings(expr ast.Expr, fn *ast.FuncDecl, depth int) ([]string, error) {
	if depth > 10 {
		return nil, fmt.Errorf("gave up following %T after %d steps", expr, depth)
	}

	switch e := expr.(type) {
	case *ast.BasicLit:
		value, err := strconv.Unquote(e.Value)
		if err != nil {
			return nil, fmt.Errorf("literal %s is not a string: %w", e.Value, err)
		}

		return []string{value}, nil
	case *ast.BinaryExpr:
		return s.concatenated(e, fn, depth)
	case *ast.Ident:
		if i := parameterIndex(fn, e.Name); i >= 0 {
			return s.arguments(fn.Name.Name, i, depth)
		}

		if value, ok := s.constants[e.Name]; ok {
			return s.strings(value, nil, depth+1)
		}

		return nil, fmt.Errorf("%s is neither a constant nor a parameter", e.Name)
	case *ast.SelectorExpr:
		return s.union(s.fields[e.Sel.Name], "a literal setting field "+e.Sel.Name, depth)
	default:
		return nil, fmt.Errorf("cannot follow a %T", expr)
	}
}

func (s *codeScan) concatenated(e *ast.BinaryExpr, fn *ast.FuncDecl, depth int) ([]string, error) {
	if e.Op != token.ADD {
		return nil, fmt.Errorf("cannot follow the operator %s", e.Op)
	}

	left, err := s.strings(e.X, fn, depth+1)
	if err != nil {
		return nil, err
	}

	right, err := s.strings(e.Y, fn, depth+1)
	if err != nil {
		return nil, err
	}

	var out []string

	for _, l := range left {
		for _, r := range right {
			out = append(out, l+r)
		}
	}

	return out, nil
}

// arguments is every value the i-th argument of the named function takes.
func (s *codeScan) arguments(function string, i, depth int) ([]string, error) {
	var out []string

	for _, site := range s.calls[function] {
		if i >= len(site.call.Args) {
			return nil, fmt.Errorf("a call of %s passes no argument %d", function, i)
		}

		values, err := s.strings(site.call.Args[i], site.in, depth+1)
		if err != nil {
			return nil, fmt.Errorf("argument %d of a call of %s: %w", i, function, err)
		}

		out = append(out, values...)
	}

	if len(out) == 0 {
		return nil, fmt.Errorf("found no call of %s", function)
	}

	return out, nil
}

func (s *codeScan) union(exprs []ast.Expr, what string, depth int) ([]string, error) {
	if len(exprs) == 0 {
		return nil, fmt.Errorf("found no %s", what)
	}

	var out []string

	for _, expr := range exprs {
		values, err := s.strings(expr, nil, depth+1)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", what, err)
		}

		out = append(out, values...)
	}

	return out, nil
}

func literalField(literal *ast.CompositeLit, name string) ast.Expr {
	for _, element := range literal.Elts {
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			if key, ok := pair.Key.(*ast.Ident); ok && key.Name == name {
				return pair.Value
			}
		}
	}

	return nil
}

// parameterIndex is the position of a parameter among the arguments of a call,
// or -1.
func parameterIndex(fn *ast.FuncDecl, name string) int {
	if fn == nil {
		return -1
	}

	i := 0

	for _, field := range fn.Type.Params.List {
		for _, parameter := range field.Names {
			if parameter.Name == name {
				return i
			}

			i++
		}
	}

	return -1
}
