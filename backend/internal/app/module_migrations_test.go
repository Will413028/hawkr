package app

import (
	"io/fs"
	"testing"
)

func TestEveryListedMigrationDirectoryIsEmbedded(t *testing.T) {
	for _, module := range migrations() {
		files, err := fs.Glob(module.Dir, "*.sql")
		if err != nil {
			t.Fatalf("%s：%v", module.Name, err)
		}
		if len(files) == 0 {
			t.Errorf("%s 沒有任何 migration", module.Name)
		}
		if _, err := fs.Stat(module.Dir, "atlas.sum"); err != nil {
			t.Errorf("%s 沒有 atlas.sum：%v", module.Name, err)
		}
	}
}
