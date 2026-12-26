package arch

import (
	"testing"
)

func TestAssemblyFileProblems(t *testing.T) {
	for name, src := range map[string]string{
		"reflect":   "package app\n\nimport _ \"reflect\"\n",
		"unsafe":    "package app\n\nimport _ \"unsafe\"\n",
		"WithValue": "package app\n\nimport c \"context\"\n\nfunc f() { _ = c.WithValue }\n",
	} {
		got, err := AssemblyFileProblems("x.go", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Errorf("%s：problems = %q，預期一條", name, got)
		}
	}
}
