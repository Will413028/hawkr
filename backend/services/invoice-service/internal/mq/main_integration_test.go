//go:build integration

package mq

import (
	"path/filepath"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/testutil/dbtest"
)

var pg = dbtest.New(dbtest.Config{
	TemplateDB:    "invoice_mq_test",
	MigrationsDir: filepath.Join("..", "..", "db", "migrations"),
})

func TestMain(m *testing.M) {
	dbtest.RunTests(m, pg)
}
