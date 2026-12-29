//go:build integration

package social

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/actor"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
)

func NewForTest(p Ports) *Module { return newModule(p) }

type (
	Ports       = ports
	Media       = model.Media
	Buyers      = actor.Buyers
	Stores      = readcache.Stores
	StoreBlocks = actor.StoreBlocks
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func DescribeLocked(l LockedSchedule) (scheduleID, postID uuid.UUID, publishAt time.Time) {
	return l.Describe()
}

func (m *Module) NotifyFollowers(ctx context.Context) error { return m.post.NotifyFollowers(ctx) }
