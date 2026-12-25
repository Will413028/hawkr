package mediatest

import (
	"context"
	"sync/atomic"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/internal/storage"
)

type MemoryStore struct {
	storage.Store
	presigns atomic.Int64
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{Store: storage.NewFake()} }

func NewStore(s storage.Store) *media.ObjectStore { return storage.Wrap(s) }

func (s *MemoryStore) ObjectStore() *media.ObjectStore { return storage.Wrap(s) }

func (s *MemoryStore) PresignPut(ctx context.Context, in storage.PresignPutInput) (storage.PresignedPut, error) {
	s.presigns.Add(1)
	return s.Store.PresignPut(ctx, in)
}

func (s *MemoryStore) Presigns() int { return int(s.presigns.Load()) }
