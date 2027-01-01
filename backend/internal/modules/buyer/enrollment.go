package buyer

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/profile"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

type EnrollmentDeps struct {
	DB     *db.DB
	Now    func() time.Time
	NewID  func() uuid.UUID
	Logger *slog.Logger
}

type Enrollment struct{ profile *profile.Service }

func NewEnrollment(d EnrollmentDeps) *Enrollment {
	required.Deps("buyer.NewEnrollment", map[string]bool{"DB": d.DB == nil, "Now": d.Now == nil, "NewID": d.NewID == nil})
	required.Deps("buyer.NewEnrollment", map[string]bool{"Logger": d.Logger == nil})
	return &Enrollment{profile: profile.New(profile.Deps{DB: d.DB, Now: d.Now, NewID: d.NewID, Logger: d.Logger})}
}

func (e *Enrollment) OnAccountCreated(ctx context.Context, ev identity.AccountCreated) error {
	return e.profile.Create(ctx, ev.AccountID, ev.Name)
}
