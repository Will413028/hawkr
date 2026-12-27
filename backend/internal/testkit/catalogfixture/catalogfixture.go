//go:build integration

package catalogfixture

import (
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
)

func ContentMatchMigration() migrate.Module {
	return migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()}
}

func New(d catalog.Deps) *catalog.Module {
	d.ContentMatch = contentmatch.New(contentmatch.Deps{DB: d.DB, Now: d.Now, NewID: d.NewID})
	return catalog.New(d)
}
