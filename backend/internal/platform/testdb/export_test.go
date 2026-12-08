package testdb

import (
	"context"
	"testing"

	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func (s *Server) Peer() *Server {
	return &Server{container: s.container, shared: true, adminURL: s.adminURL, templates: map[string]*template{}}
}

func (s *Server) AdminURL() string { return s.adminURL }

type RunFunc = runFunc

func StartWith(ctx context.Context, run RunFunc) (*Server, error) { return start(ctx, run, "") }

func RealRun(ctx context.Context, img string, opts ...testcontainers.ContainerCustomizer) (*tcpostgres.PostgresContainer, error) {
	return tcpostgres.Run(ctx, img, opts...)
}

func (s *Server) NewDBReporting(t *testing.T, report func(...any), steps ...Step) *db.DB {
	d, _ := s.newDB(t, report, steps...)
	return d
}
