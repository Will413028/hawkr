package arch

import (
	"strings"
	"testing"
)

func TestModuleConstructorsGetEveryRequiredDependency(t *testing.T) {
	t.Parallel()
	root := moduleRoot(t)
	required, err := requiredDeps(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(required[constructor{"shipping", "New"}]) == 0 {
		t.Fatal("no required dependencies found for shipping.New")
	}
	found, err := TreeMissingDeps(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Fatalf("these calls panic at run time:\n%s", strings.Join(found, "\n"))
	}
}

func TestFileMissingDepsReadsImportsAliasesAndTheOwnPackage(t *testing.T) {
	t.Parallel()
	required := map[constructor][]string{{"shipping", "New"}: {"DB", "NewID"}}
	const imports = `import "` + modulesPath + `shipping"; `
	for _, c := range []struct {
		name, file, src string
		want            int
	}{
		{"complete", "internal/app/a_test.go", `package app; ` + imports + `var _ = shipping.New(shipping.Deps{DB: d, NewID: n})`, 0},
		{"missing", "internal/app/a_test.go", `package app; ` + imports + `var _ = shipping.New(shipping.Deps{DB: d})`, 1},
		{"alias", "internal/app/a_test.go", `package app; import s "` + modulesPath + `shipping"; var _ = s.New(s.Deps{})`, 2},
		{"own package", "internal/modules/shipping/a_test.go", `package shipping; var _ = New(Deps{DB: d})`, 1},
		{"dot import", "internal/app/a_test.go", `package app; import . "` + modulesPath + `shipping"; var _ = New(Deps{DB: d})`, 1},
		{"another package's New", "internal/app/a_test.go", `package app; var _ = New(Deps{})`, 0},
		{"deps before other arguments", "internal/modules/shipping/a_test.go", `package shipping; var _ = New(Deps{DB: d}, other{})`, 1},
		{"deps in a variable", "internal/app/a_test.go", `package app; ` + imports + `var deps = shipping.Deps{DB: d}; var _ = shipping.New(deps)`, 1},
		{"deps in a field of the own package", "internal/modules/shipping/a_test.go", `package shipping; func f() { s.deps = Deps{DB: d} }`, 1},
		{"deps of another constructor", "internal/app/a_test.go", `package app; ` + imports + `var _ = shipping.NewReader(shipping.Deps{DB: d})`, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			found, err := FileMissingDeps(c.file, []byte(c.src), required)
			if err != nil {
				t.Fatal(err)
			}
			if len(found) != c.want {
				t.Fatalf("found %v, want %d", found, c.want)
			}
		})
	}
}
