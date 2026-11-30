package testdb

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestStartExternalURLProbeFailureDoesNotRunContainer(t *testing.T) {
	t.Setenv(ExternalURLEnv, "postgres://postgres:postgres@127.0.0.1:1/postgres?sslmode=disable")
	_, err := start(context.Background(), func(context.Context, string, ...testcontainers.ContainerCustomizer) (*tcpostgres.PostgresContainer, error) {
		t.Fatal("container run called with external database URL")
		return nil, nil
	}, os.Getenv(ExternalURLEnv))
	if err == nil || !strings.Contains(err.Error(), "probe") {
		t.Fatalf("Start error = %v, want probe error", err)
	}
}
