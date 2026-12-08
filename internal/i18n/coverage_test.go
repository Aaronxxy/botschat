package i18n_test

// Every Chinese string literal in the server code must either be a translation key (see keyArg)
// with an English version, sit in a log call (logs stay Chinese), or be marked with a comment
// `i18n-ignore` on its line or the line before (text that must stay Chinese: patterns matched
// against Chinese input, protocol values, the Chinese side of a bilingual line).

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"pichat/internal/i18n"
	_ "pichat/internal/server"
	_ "pichat/internal/tools"
	_ "pichat/internal/update"
)

var cjk = regexp.MustCompile(`[\p{Han}，。：；！？、（）「」『』…—]`)

// keyArg: function or method name → index of its translation key argument.
var keyArg = map[string]int{"errf": 2, "badRequest": 0, "T": 1, "K": 0, "Errorf": 0, "t": 0, "ta": 1}

type finding struct{ at, text string }

func scanFile(t *testing.T, path string) (keys, loose []finding) {
	fset := token.NewFileSet()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(src), "\n")
	ignored := func(p token.Pos) bool {
		l := fset.Position(p).Line - 1
		return strings.Contains(lines[l], "i18n-ignore") || (l > 0 && strings.Contains(lines[l-1], "i18n-ignore"))
	}
	at := func(p token.Pos) string {
		pos := fset.Position(p)
		rel, _ := filepath.Rel("../..", pos.Filename)
		return rel + ":" + strconv.Itoa(pos.Line)
	}
	handled := map[*ast.BasicLit]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		var name string
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			name = fn.Name
		case *ast.SelectorExpr:
			name = fn.Sel.Name
			// Logs stay Chinese: s.log.Info(…), slog.Warn(…), a.log(…) …
			if x, ok := fn.X.(*ast.SelectorExpr); ok && x.Sel.Name == "log" {
				markAll(call, handled)
			}
			if x, ok := fn.X.(*ast.Ident); ok && (x.Name == "slog" || x.Name == "log") {
				markAll(call, handled)
			}
		}
		if i, ok := keyArg[name]; ok && i < len(call.Args) {
			if lit, ok := call.Args[i].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil && cjk.MatchString(s) {
					keys = append(keys, finding{at(lit.Pos()), s})
				}
				handled[lit] = true
			}
		}
		return true
	})
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING || handled[lit] || ignored(lit.Pos()) {
			return true
		}
		if s, err := strconv.Unquote(lit.Value); err == nil && cjk.MatchString(s) {
			loose = append(loose, finding{at(lit.Pos()), strings.SplitN(s, "\n", 2)[0]})
		}
		return true
	})
	return keys, loose
}

func markAll(n ast.Node, handled map[*ast.BasicLit]bool) {
	ast.Inspect(n, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok {
			handled[lit] = true
		}
		return true
	})
}

func goFiles(t *testing.T) []string {
	var out []string
	for _, root := range []string{"../../internal", "../../cmd"} {
		filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") && !strings.Contains(filepath.Base(p), "i18n_en") {
				out = append(out, p)
			}
			return nil
		})
	}
	sort.Strings(out)
	return out
}

var verb = regexp.MustCompile(`%[-+# 0]*[0-9]*(\.[0-9]+)?[a-zA-Z%]`)

func TestServerTextIsTranslated(t *testing.T) {
	var missing, loose, verbs []string
	seen := map[string]bool{}
	for _, p := range goFiles(t) {
		keys, l := scanFile(t, p)
		for _, k := range keys {
			e, ok := i18n.English(k.text)
			if !ok {
				if !seen[k.text] {
					missing = append(missing, k.at+" "+strconv.Quote(k.text))
					seen[k.text] = true
				}
				continue
			}
			if strings.Join(verb.FindAllString(k.text, -1), " ") != strings.Join(verb.FindAllString(e, -1), " ") {
				verbs = append(verbs, k.at+" "+strconv.Quote(k.text)+" → "+strconv.Quote(e))
			}
			if cjk.MatchString(e) {
				verbs = append(verbs, k.at+" English still has Chinese: "+strconv.Quote(e))
			}
		}
		for _, x := range l {
			loose = append(loose, x.at+" "+x.text)
		}
	}
	if c := i18n.Conflicts(); len(c) > 0 {
		t.Errorf("%d keys have two different English versions:\n%s", len(c), strings.Join(c, "\n"))
	}
	if len(loose) > 0 {
		t.Errorf("%d Chinese strings are not translation keys (wrap them in errf/badRequest/s.t/c.t/s.ta/i18n.T/i18n.K/i18n.Errorf, or mark i18n-ignore):\n%s", len(loose), strings.Join(loose, "\n"))
	}
	if len(missing) > 0 {
		t.Errorf("%d keys have no English version:\n%s", len(missing), strings.Join(missing, "\n"))
	}
	if len(verbs) > 0 {
		t.Errorf("%d English versions change the format verbs or are not English:\n%s", len(verbs), strings.Join(verbs, "\n"))
	}
}
