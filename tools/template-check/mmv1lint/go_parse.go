package mmv1lint

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"text/template/parse"
)

type parsedGoFile struct {
	fset *token.FileSet
	file *ast.File
}

// parseGoFiles parses Go source into one or more ASTs with original 1-based line
// numbers preserved. For .tmpl files (or plain .go files whose Before content came
// from a .go.tmpl -> .go rename), it masks template directives via text/template/parse
// for "beta" (and "ga" when TargetVersionName is referenced).
func parseGoFiles(path string, src []byte, mode parser.Mode) ([]parsedGoFile, error) {
	if len(bytes.TrimSpace(src)) == 0 {
		return nil, nil
	}

	if !strings.HasSuffix(path, ".tmpl") {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, src, mode)
		if err == nil {
			return []parsedGoFile{{fset: fset, file: file}}, nil
		}
		if !bytes.Contains(src, []byte("{{")) {
			return nil, err
		}
	}

	versions := templateTargetVersions(src)
	var out []parsedGoFile
	for _, ver := range versions {
		masked, err := maskGoTemplate(src, ver)
		if err != nil {
			return nil, err
		}
		if len(bytes.TrimSpace(masked)) == 0 {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, masked, mode)
		if err != nil {
			return nil, err
		}
		out = append(out, parsedGoFile{fset: fset, file: file})
	}
	return out, nil
}

func templateTargetVersions(src []byte) []string {
	if bytes.Contains(src, []byte("TargetVersionName")) {
		return []string{"beta", "ga"}
	}
	return []string{"beta"}
}

// maskGoTemplate replaces Go text/template directives, template comments, and
// inactive TargetVersionName branches with spaces while preserving '\n' 1:1 so
// Go parsers and scanners report exact original byte offsets and line numbers.
func maskGoTemplate(src []byte, targetVer string) ([]byte, error) {
	tree := parse.New("tmpl")
	tree.Mode = parse.SkipFuncCheck
	trees := make(map[string]*parse.Tree)
	if _, err := tree.Parse(string(src), "{{", "}}", trees); err != nil {
		return nil, err
	}

	out := make([]byte, len(src))
	for i, b := range src {
		if b == '\n' {
			out[i] = '\n'
		} else {
			out[i] = ' '
		}
	}

	var walk func(node parse.Node)
	walk = func(node parse.Node) {
		if node == nil {
			return
		}
		switch n := node.(type) {
		case *parse.ListNode:
			if n == nil {
				return
			}
			for _, child := range n.Nodes {
				walk(child)
			}
		case *parse.TextNode:
			if len(n.Text) == 0 {
				return
			}
			pos := int(n.Pos)
			if pos < 0 || pos > len(src) {
				return
			}
			if off := bytes.Index(src[pos:], n.Text); off >= 0 {
				copy(out[pos+off:], n.Text)
			}
		case *parse.ActionNode:
			// Preserve escaped brace literals ({{"{{"}} / {{"}}"}}) so Go
			// composite literals in .go.tmpl files still parse with exact offsets.
			if n.Pipe != nil && len(n.Pipe.Decl) == 0 && len(n.Pipe.Cmds) == 1 && len(n.Pipe.Cmds[0].Args) == 1 {
				if s, ok := n.Pipe.Cmds[0].Args[0].(*parse.StringNode); ok && (s.Text == "{{" || s.Text == "}}") {
					if pos := int(s.Pos); pos >= 0 && pos+len(s.Text) <= len(out) {
						copy(out[pos:], s.Text)
					}
				}
			}
		case *parse.IfNode:
			if cond, ok := evalTargetVersionCond(n.Pipe, targetVer); ok {
				if cond {
					walk(n.List)
				} else {
					walk(n.ElseList)
				}
				return
			}
			walk(n.List)
			walk(n.ElseList)
		case *parse.RangeNode:
			walk(n.List)
			walk(n.ElseList)
		case *parse.WithNode:
			walk(n.List)
			walk(n.ElseList)
		}
	}
	for _, tr := range trees {
		walk(tr.Root)
	}

	return out, nil
}

func evalTargetVersionCond(node parse.Node, targetVer string) (bool, bool) {
	switch n := node.(type) {
	case *parse.PipeNode:
		if n == nil || len(n.Cmds) != 1 {
			return false, false
		}
		return evalTargetVersionCond(n.Cmds[0], targetVer)
	case *parse.CommandNode:
		if len(n.Args) == 0 {
			return false, false
		}
		ident, ok := n.Args[0].(*parse.IdentifierNode)
		if !ok {
			return false, false
		}
		switch ident.Ident {
		case "eq", "ne":
			if len(n.Args) != 3 {
				return false, false
			}
			s, ok := matchTargetVersionComparison(n.Args[1], n.Args[2])
			if !ok {
				return false, false
			}
			eq := targetVer == s
			if ident.Ident == "ne" {
				return !eq, true
			}
			return eq, true
		case "not":
			if len(n.Args) != 2 {
				return false, false
			}
			v, ok := evalTargetVersionCond(n.Args[1], targetVer)
			return !v, ok
		case "and":
			allTrue := true
			for _, arg := range n.Args[1:] {
				v, ok := evalTargetVersionCond(arg, targetVer)
				if ok && !v {
					return false, true
				}
				if !ok {
					allTrue = false
				}
			}
			return allTrue, allTrue
		case "or":
			allFalse := true
			for _, arg := range n.Args[1:] {
				v, ok := evalTargetVersionCond(arg, targetVer)
				if ok && v {
					return true, true
				}
				if !ok {
					allFalse = false
				}
			}
			return false, allFalse
		}
	}
	return false, false
}

func matchTargetVersionComparison(a, b parse.Node) (string, bool) {
	if isTargetVersionNode(a) {
		if s, ok := b.(*parse.StringNode); ok {
			return s.Text, true
		}
	}
	if isTargetVersionNode(b) {
		if s, ok := a.(*parse.StringNode); ok {
			return s.Text, true
		}
	}
	return "", false
}

func isTargetVersionNode(n parse.Node) bool {
	switch x := n.(type) {
	case *parse.VariableNode:
		return len(x.Ident) > 0 && x.Ident[len(x.Ident)-1] == "TargetVersionName"
	case *parse.FieldNode:
		return len(x.Ident) > 0 && x.Ident[len(x.Ident)-1] == "TargetVersionName"
	}
	return false
}

func lineAt(src []byte, line int) string {
	if line <= 0 {
		return ""
	}
	lines := strings.Split(string(src), "\n")
	if line > len(lines) {
		return ""
	}
	return lines[line-1]
}
