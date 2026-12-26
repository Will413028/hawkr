package arch

import (
	"strings"
	"testing"
)

func TestTestDoublesAreImportedOnlyByTestsAndTestkit(t *testing.T) {
	const src = `package x

import _ "` + modulesPath + `media/mediatest"
`
	for name, c := range map[string]struct {
		file string
		want bool
	}{
		"測試檔":        {"internal/app/x_test.go", false},
		"testkit":    {"internal/testkit/sellerfixture/media.go", false},
		"替身自己":       {"internal/modules/media/mediatest/store.go", false},
		"正式程式":       {"internal/app/media.go", true},
		"模組根":        {"internal/modules/media/module.go", true},
		"測試輔助但不是測試檔": {"internal/httpapi/httpapitest/modules.go", true},
	} {
		got, err := TestDoubleImportProblems(c.file, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if (len(got) != 0) != c.want {
			t.Errorf("%s：違規 = %q", name, got)
		}
	}
}

func TestTestDoublePackagesFollowTheDependencyTable(t *testing.T) {
	pkg := func(from, to string) []Package {
		return []Package{{ImportPath: ModulePath + "/internal/modules/" + from, Imports: []string{ModulePath + "/internal/modules/" + to}}}
	}
	deps := map[string][]string{"media": nil, "buyer": {"media"}, "identity": nil}
	modules := []string{"media", "buyer", "identity"}
	for name, c := range map[string]struct {
		pkgs []Package
		want bool
	}{
		"依賴表內的測試替身": {pkg("buyer", "media/mediatest"), false},
		"替身讀自己的內部":  {pkg("media/mediatest", "media/internal/storage"), false},
		"依賴表外的測試替身": {pkg("identity", "media/mediatest"), true},
		"替身讀別人的內部":  {pkg("media/mediatest", "buyer/internal/x"), true},
	} {
		got := Check(c.pkgs, deps, modules)
		if (len(got) != 0) != c.want {
			t.Errorf("%s：違規 = %v", name, got)
		}
		if internal := CheckInternal(c.pkgs, map[string]InternalGraph{"media": {}, "buyer": {}, "identity": {}}, modules); len(internal) != 0 && strings.Contains(c.pkgs[0].ImportPath, "mediatest") {
			t.Errorf("%s：替身套件被當成模組實作：%v", name, internal)
		}
	}
}
