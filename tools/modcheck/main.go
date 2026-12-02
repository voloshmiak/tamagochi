package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const modulePath = "github.com/voloshmiak/tamagochi/internal/"

var modules = []string{"auth", "pets", "social", "trade", "leaderboard", "notify", "brain", "replica", "realtime"}

var allowedImports = map[string][]string{
	"pets":    {"brain"},
	"replica": {"brain"},
}

var tableOwner = map[string]string{
	"users":                    "auth",
	"email_verifications":      "auth",
	"password_resets":          "auth",
	"user_identities":          "auth",
	"pets":                     "pets",
	"pet_traits":               "pets",
	"items":                    "pets",
	"inventories":              "pets",
	"inventory_items":          "pets",
	"friendships":              "social",
	"push_subscriptions":       "notify",
	"notification_preferences": "notify",
	"trade_offers":             "trade",
	"trade_idempotency_keys":   "trade",
}

var (
	queryName = regexp.MustCompile(`^--\s*name:\s*(\w+)`)
	tableRef  = regexp.MustCompile(`(?i)\b(?:from|join|into|update)\s+([a-z_]+)`)
)

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	queries, problems := queryOwners(filepath.Join(root, "internal", "platform", "pg", "queries"))
	for _, m := range modules {
		problems = append(problems, checkModule(filepath.Join(root, "internal", m), m, queries)...)
	}
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, p)
		}
		os.Exit(1)
	}
	fmt.Println("modcheck: modules talk to each other only through ports")
}

func queryOwners(dir string) (map[string]string, []string) {
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil || len(files) == 0 {
		return nil, []string{fmt.Sprintf("no query files in %s", dir)}
	}
	owners := make(map[string]string)
	var problems []string
	for _, f := range files {
		blocks, err := readQueries(f)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		for name, sql := range blocks {
			owner := ""
			for _, m := range tableRef.FindAllStringSubmatch(sql, -1) {
				table := strings.ToLower(m[1])
				t, ok := tableOwner[table]
				if !ok {
					if table == "set" || table == "unnest" {
						continue
					}
					problems = append(problems, fmt.Sprintf("%s: query %s uses table %q that has no owner module", f, name, table))
					continue
				}
				if owner != "" && owner != t {
					problems = append(problems, fmt.Sprintf("%s: query %s touches tables of %s and %s", f, name, owner, t))
				}
				owner = t
			}
			if owner != "" {
				owners[name] = owner
			}
		}
	}
	return owners, problems
}

func readQueries(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	blocks := make(map[string]string)
	current := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if m := queryName.FindStringSubmatch(line); m != nil {
			current = m[1]
			continue
		}
		if current != "" && !strings.HasPrefix(strings.TrimSpace(line), "--") {
			blocks[current] += line + "\n"
		}
	}
	return blocks, sc.Err()
}

func checkModule(dir, module string, queries map[string]string) []string {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	fset := token.NewFileSet()
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			problems = append(problems, err.Error())
			continue
		}
		for _, imp := range file.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			other, ok := strings.CutPrefix(p, modulePath)
			if !ok {
				continue
			}
			other, _, _ = strings.Cut(other, "/")
			if other == module || other == "platform" || other == "api" || slices.Contains(allowedImports[module], other) {
				continue
			}
			problems = append(problems, fmt.Sprintf("%s: module %s imports module %s directly; use a port", fset.Position(imp.Pos()), module, other))
		}
		receivers := queryReceivers(file)
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !isQueries(sel.X, receivers) {
				return true
			}
			if owner, ok := queries[sel.Sel.Name]; ok && owner != module {
				problems = append(problems, fmt.Sprintf("%s: module %s runs query %s on tables of module %s", fset.Position(sel.Pos()), module, sel.Sel.Name, owner))
			}
			return true
		})
	}
	return problems
}

func queryReceivers(file *ast.File) map[string]bool {
	names := make(map[string]bool)
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, rhs := range n.Rhs {
				if i < len(n.Lhs) && isQueriesConstructor(rhs) {
					if id, ok := n.Lhs[i].(*ast.Ident); ok {
						names[id.Name] = true
					}
				}
			}
		case *ast.Field:
			if star, ok := n.Type.(*ast.StarExpr); ok && isSelector(star.X, "pgdb", "Queries") {
				for _, id := range n.Names {
					names[id.Name] = true
				}
			}
		}
		return true
	})
	return names
}

func isQueries(x ast.Expr, receivers map[string]bool) bool {
	if id, ok := x.(*ast.Ident); ok {
		return receivers[id.Name]
	}
	return isQueriesConstructor(x)
}

func isQueriesConstructor(x ast.Expr) bool {
	call, ok := x.(*ast.CallExpr)
	return ok && (isSelector(call.Fun, "pg", "Queries") || isSelector(call.Fun, "pgdb", "New"))
}

func isSelector(x ast.Expr, pkg, name string) bool {
	sel, ok := x.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg
}
