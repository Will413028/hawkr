//go:build integration

package catalog

import (
	"context"
	"sync"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type restockRecorder struct {
	mu         sync.Mutex
	notified   []RestockTargeted
	onNotify   func()
	failNotify error
}

func (r *restockRecorder) handle(_ context.Context, event RestockTargeted) error {
	r.mu.Lock()
	r.notified = append(r.notified, event)
	hook := r.onNotify
	r.mu.Unlock()
	if hook != nil {
		hook()
	}
	return r.failNotify
}

func (r *restockRecorder) skus() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []uuid.UUID
	for _, event := range r.notified {
		out = append(out, event.SKUID)
	}
	return out
}
