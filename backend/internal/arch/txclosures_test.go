package arch

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type listedSource struct {
	ImportPath string
	Dir        string
	Export     string
	GoFiles    []string
	CgoFiles   []string
	DepOnly    bool
}

var (
	listSourcesOnce sync.Once
	listedSources   []listedSource
	listSourcesErr  error
)

func listSources(t *testing.T) []listedSource {
	t.Helper()
	root := moduleRoot(t)
	listSourcesOnce.Do(func() {
		cmd := exec.CommandContext(t.Context(), "go", "list", "-export", "-deps",
			"-json=ImportPath,Dir,Export,GoFiles,CgoFiles,DepOnly", "./cmd/...", "./internal/...")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GOWORK=off")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			listSourcesErr = errors.New(err.Error() + "\n" + stderr.String())
			return
		}
		dec := json.NewDecoder(bytes.NewReader(out))
		for dec.More() {
			var p listedSource
			if err := dec.Decode(&p); err != nil {
				listSourcesErr = err
				return
			}
			listedSources = append(listedSources, p)
		}
	})
	if listSourcesErr != nil {
		t.Fatalf("go list 失敗：%v", listSourcesErr)
	}
	return listedSources
}

func exportImporter(fset *token.FileSet, sources []listedSource) types.Importer {
	exports := map[string]string{}
	for _, p := range sources {
		exports[p.ImportPath] = p.Export
	}
	return importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(exports[path])
	})
}

func checkTypes(fset *token.FileSet, imp types.Importer, path string, files []*ast.File, cgo bool) (*types.Info, error) {
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
		Instances:  map[*ast.Ident]types.Instance{},
	}
	conf := types.Config{Importer: imp, FakeImportC: cgo}
	if cgo {
		conf.Error = func(error) {}
	}
	_, err := conf.Check(path, fset, files, info)
	if cgo {
		err = nil
	}
	return info, err
}

func TestTransactionClosuresCanBeRerun(t *testing.T) {
	sources := listSources(t)
	fset := token.NewFileSet()
	imp := exportImporter(fset, sources)
	packages, closures, byValue := 0, 0, 0
	for _, p := range sources {
		if p.DepOnly || !strings.HasPrefix(p.ImportPath, ModulePath+"/") {
			continue
		}
		var files []*ast.File
		for _, name := range append(append([]string{}, p.GoFiles...), p.CgoFiles...) {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		info, err := checkTypes(fset, imp, p.ImportPath, files, len(p.CgoFiles) > 0)
		if err != nil {
			t.Fatalf("%s 型別檢查失敗：%v", p.ImportPath, err)
		}
		res := CheckTxClosures(fset, files, info)
		packages++
		closures += res.Closures
		byValue += res.ByValue
		for _, v := range res.Violations {
			t.Error(v)
		}
	}
	if packages < 100 || closures < 300 || byValue < 3 {
		t.Fatalf("只掃到 %d 個套件、%d 個閉包、其中以函式值傳遞的 %d 個：檢查範圍不對", packages, closures, byValue)
	}
}

const txFixtureHead = `package x

import "context"

type DB struct{}

func (DB) InTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

func (DB) InReadSnapshot(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type report struct {
	n    int
	list []int
}

type deps struct {
	Tx func(context.Context, func(context.Context) error) error
}

var global int

func one() (int, error) { return 1, nil }

func f(ctx context.Context, db DB, d deps, cond bool, out *int) {
	var n, last int
	var list []int
	var rep report
	seen := map[int]bool{}
	_, _, _, _, _, _, _ = n, last, list, rep, seen, cond, out
`

func TestCheckTxClosuresFlagsStateThatSurvivesARerun(t *testing.T) {
	in := func(body string) string {
		return "_ = db.InTx(ctx, func(ctx context.Context) error {\n" + body + "\nreturn nil\n})"
	}
	cases := []struct {
		name, body string
		want       int
	}{
		{"goroutine", in("go func() {}()"), 1},
		{"加等於", in("n += 1"), 1},
		{"減等於", in("n -= 1"), 1},
		{"遞增", in("n++"), 1},
		{"遞減指標指向的值", in("*out--"), 1},
		{"append", in("list = append(list, 1)"), 1},
		{"max", in("last = max(last, 2)"), 1},
		{"欄位累加", in("rep.n++"), 1},
		{"欄位 append", in("rep.list = append(rep.list, 1)"), 1},
		{"map 寫入", in("seen[1] = true"), 1},
		{"delete", in("delete(seen, 1)"), 1},
		{"套件層變數", in("global++"), 1},
		{"巢狀函式字面值裡累加", in("g := func() { n++ }\ng()"), 1},
		{"只在分支裡重設", in("if cond { n = 0 }\nn++"), 1},
		{"累加之後才重設", in("n++\nn = 0"), 1},
		{"只重設另一個欄位", in("rep.list = nil\nrep.n++"), 1},
		{"以函式值傳遞", "run := db.InTx\n_ = run(ctx, func(ctx context.Context) error { n++; return nil })", 1},
		{"函式值存在欄位", "_ = d.Tx(ctx, func(ctx context.Context) error { n++; return nil })", 1},
		{"先存成區域變數的閉包", "work := func(ctx context.Context) error { n++; return nil }\n_ = db.InTx(ctx, work)", 1},
		{"開頭重設後累加", in("n = 0\nn += 1\nn++"), 0},
		{"截成空的之後累加", in("list = list[:0]\nlist = append(list, 1)"), 0},
		{"只截掉一部分", in("list = list[:1]\nlist = append(list, 1)"), 2},
		{"同一分支裡重設後累加", in("if cond { list = nil\nlist = append(list, 1) }"), 0},
		{"整個結構重設後改欄位", in("rep = report{}\nrep.n++\nrep.list = append(rep.list, 1)"), 0},
		{"多重賦值重設", in("v, err := one()\nif err != nil { return err }\nn, last = v, v\nn++\nlast++"), 0},
		{"map 重建後寫入", in("seen = map[int]bool{}\nseen[1] = true\ndelete(seen, 1)"), 0},
		{"閉包內的變數", in("m := 0\nm++\nvar acc []int\nacc = append(acc, 1)\nn = len(acc) + m"), 0},
		{"切片元素寫入", in("list[0] = 1"), 0},
		{"條件賦值不在範圍", in("if cond { n = 1 }"), 0},
		{"唯讀快照", "_ = db.InReadSnapshot(ctx, func(ctx context.Context) error { n++; return nil })", 0},
		{"不是交易的閉包", "g := func() { n++ }\ng()", 0},
	}
	sources := listSources(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "x.go", txFixtureHead+c.body+"\n}\n", 0)
			if err != nil {
				t.Fatal(err)
			}
			info, err := checkTypes(fset, exportImporter(fset, sources), "x", []*ast.File{file}, false)
			if err != nil {
				t.Fatal(err)
			}
			res := CheckTxClosures(fset, []*ast.File{file}, info)
			if len(res.Violations) != c.want {
				t.Fatalf("違規 %d 處，預期 %d：%v", len(res.Violations), c.want, res.Violations)
			}
			for _, v := range res.Violations {
				if !strings.Contains(v, txClosureBoundary) {
					t.Fatalf("失敗訊息沒有寫出檢查界線：%s", v)
				}
			}
		})
	}
}
