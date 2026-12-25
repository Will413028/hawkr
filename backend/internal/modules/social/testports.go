//go:build integration

package social

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/actor"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/post"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/screen"
)

type (
	Ports             = ports
	Media             = model.Media
	FingerprintReader = fingerprintReader
	ContentMatcher    = contentMatcher
	MatchCandidates   = screen.CandidateSource
	Buyers            = actor.Buyers
	Stores            = readcache.Stores
	StoreBlocks       = actor.StoreBlocks
	ProductVerifier   = post.ProductVerifier
)

func PortsOf(d Deps) Ports { return portsOf(d) }

func NewWithPorts(p Ports) *Module { return newModule(p) }

func DescribeLocked(l LockedSchedule) (scheduleID, postID uuid.UUID, publishAt time.Time) {
	return l.Describe()
}
