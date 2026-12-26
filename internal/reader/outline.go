package reader

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strings"
)

// Symbol represents a top-level or nested code symbol with its line span.
type Symbol struct {
	Kind      string
	Name      string
	Signature string
	StartLine int
	EndLine   int
}

// ExtractOutline extracts structural symbols with line ranges for major languages.
// For Go files it uses the standard library AST parser; for Python, JS/TS, Rust, Java,
// C/C++, and Markdown it uses fast zero-dependency structural scanners.
func ExtractOutline(path string, content string) []Symbol {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".go":
		if syms := extractGoAST(path, content); len(syms) > 0 {
			return syms
		}
	case ".py":
		return extractPython(content)
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
		return extractJSTS(content)
	case ".rs":
		return extractRust(content)
	case ".md", ".markdown":
		return extractMarkdown(content)
	}
	return extractBraceLang(content)
}

func extractGoAST(path, content string) []Symbol {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, content, 0)
	if err != nil {
		return nil
	}
	lines := strings.Split(content, "\n")
	var syms []Symbol
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			start := fset.Position(d.Pos()).Line
			end := fset.Position(d.End()).Line
			sig := ""
			if start >= 1 && start <= len(lines) {
				sig = strings.TrimSpace(strings.TrimSuffix(lines[start-1], "{"))
			}
			kind := "func"
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				kind = "method"
			}
			syms = append(syms, Symbol{
				Kind:      kind,
				Name:      name,
				Signature: sig,
				StartLine: start,
				EndLine:   end,
			})
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				start := fset.Position(ts.Pos()).Line
				end := fset.Position(ts.End()).Line
				kind := "type"
				switch ts.Type.(type) {
				case *ast.StructType:
					kind = "struct"
				case *ast.InterfaceType:
					kind = "interface"
				}
				syms = append(syms, Symbol{
					Kind:      kind,
					Name:      ts.Name.Name,
					Signature: fmt.Sprintf("type %s %s", ts.Name.Name, kind),
					StartLine: start,
					EndLine:   end,
				})
			}
		}
	}
	return syms
}

var (
	rePyDecl   = regexp.MustCompile(`^([ \t]*)(async\s+def|def|class)\s+([A-Za-z_][A-Za-z0-9_]*)(.*)$`)
	reJSDecl   = regexp.MustCompile(`^\s*(?:export\s+)?(?:default\s+)?(?:async\s+)?(function|class|interface|type|enum)\s+([A-Za-z_$][A-Za-z0-9_$]*)`)
	reJSConst  = regexp.MustCompile(`^\s*(?:export\s+)?const\s+([A-Za-z_$][A-Za-z0-9_$]*)\s*=\s*(?:async\s+)?(?:\([^)]*\)|[A-Za-z_$][A-Za-z0-9_$]*)\s*=>`)
	reRustDecl = regexp.MustCompile(`^\s*(?:pub(?:\([^)]*\))?\s+)?(?:async\s+)?(?:unsafe\s+)?(fn|struct|enum|trait|impl|mod)\s+([A-Za-z_][A-Za-z0-9_<>:]*)`)
	reMDHead   = regexp.MustCompile(`^(#{1,4})\s+(.+)$`)
	reGenDecl  = regexp.MustCompile(`^\s*(?:public|private|protected|static|final|abstract|export|virtual|inline|\s)*(class|struct|interface|enum|func|fn|def)\s+([A-Za-z_][A-Za-z0-9_]*)`)
)

func extractPython(content string) []Symbol {
	lines := strings.Split(content, "\n")
	var syms []Symbol
	for i, line := range lines {
		m := rePyDecl.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		indent := len(strings.ReplaceAll(m[1], "\t", "    "))
		end := i + 1
		for j := i + 1; j < len(lines); j++ {
			trimmed := strings.TrimSpace(lines[j])
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			curIndent := len(lines[j]) - len(strings.TrimLeft(lines[j], " \t"))
			if curIndent <= indent {
				break
			}
			end = j + 1
		}
		sig := strings.TrimSpace(line)
		if len(sig) > 100 {
			sig = sig[:97] + "..."
		}
		syms = append(syms, Symbol{
			Kind:      m[2],
			Name:      m[3],
			Signature: sig,
			StartLine: i + 1,
			EndLine:   end,
		})
	}
	return syms
}

func extractJSTS(content string) []Symbol {
	lines := strings.Split(content, "\n")
	var syms []Symbol
	for i, line := range lines {
		if m := reJSDecl.FindStringSubmatch(line); m != nil {
			end := findBraceBlockEnd(lines, i)
			syms = append(syms, Symbol{
				Kind:      m[1],
				Name:      m[2],
				Signature: cleanSig(line),
				StartLine: i + 1,
				EndLine:   end,
			})
			continue
		}
		if m := reJSConst.FindStringSubmatch(line); m != nil {
			end := findBraceBlockEnd(lines, i)
			syms = append(syms, Symbol{
				Kind:      "const=>",
				Name:      m[1],
				Signature: cleanSig(line),
				StartLine: i + 1,
				EndLine:   end,
			})
		}
	}
	return syms
}

func extractRust(content string) []Symbol {
	lines := strings.Split(content, "\n")
	var syms []Symbol
	for i, line := range lines {
		if m := reRustDecl.FindStringSubmatch(line); m != nil {
			end := findBraceBlockEnd(lines, i)
			syms = append(syms, Symbol{
				Kind:      m[1],
				Name:      m[2],
				Signature: cleanSig(line),
				StartLine: i + 1,
				EndLine:   end,
			})
		}
	}
	return syms
}

func extractMarkdown(content string) []Symbol {
	lines := strings.Split(content, "\n")
	var syms []Symbol
	for i, line := range lines {
		if m := reMDHead.FindStringSubmatch(line); m != nil {
			syms = append(syms, Symbol{
				Kind:      fmt.Sprintf("h%d", len(m[1])),
				Name:      strings.TrimSpace(m[2]),
				Signature: strings.TrimSpace(line),
				StartLine: i + 1,
				EndLine:   i + 1,
			})
		}
	}
	return syms
}

func extractBraceLang(content string) []Symbol {
	lines := strings.Split(content, "\n")
	var syms []Symbol
	for i, line := range lines {
		if m := reGenDecl.FindStringSubmatch(line); m != nil {
			end := findBraceBlockEnd(lines, i)
			syms = append(syms, Symbol{
				Kind:      m[1],
				Name:      m[2],
				Signature: cleanSig(line),
				StartLine: i + 1,
				EndLine:   end,
			})
		}
	}
	return syms
}

func findBraceBlockEnd(lines []string, start int) int {
	depth := 0
	opened := false
	for i := start; i < len(lines); i++ {
		for _, ch := range lines[i] {
			if ch == '{' {
				depth++
				opened = true
			} else if ch == '}' {
				depth--
				if opened && depth <= 0 {
					return i + 1
				}
			}
		}
		if !opened && strings.HasSuffix(strings.TrimSpace(lines[i]), ";") {
			return i + 1
		}
	}
	return start + 1
}

func cleanSig(line string) string {
	s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), "{"))
	if len(s) > 100 {
		s = s[:97] + "..."
	}
	return s
}
