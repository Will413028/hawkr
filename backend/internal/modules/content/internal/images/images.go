package images

import (
	"context"
	"slices"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/content/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Service struct {
	Media model.Media
}

func New(mediaClient model.Media) *Service {
	return &Service{Media: mediaClient}
}

func NewSlot(field, token, current string) Slot {
	return Slot{Field: field, Token: token, Current: current}
}

func adminUploader(adminID ids.AdminID) media.Uploader {
	return media.Uploader{AdminID: adminID}
}

type Slot struct {
	Field   string
	Token   string
	Current string
}

type Resolved struct {
	Field   string
	Key     string
	AssetID *uuid.UUID
}

func Require(ctx context.Context, slots ...Slot) error {
	for _, s := range slots {
		if s.Token == "" && s.Current == "" {
			return apperr.ForUser(apperr.KindInvalidInput, media.ImageRequiredMessage(ctx)).On(s.Field)
		}
	}
	return nil
}

func (m *Service) Confirm(ctx context.Context, adminID ids.AdminID, slots ...Slot) ([]Resolved, error) {
	if err := Require(ctx, slots...); err != nil {
		return nil, err
	}
	out := make([]Resolved, len(slots))
	for i, s := range slots {
		if s.Token == "" {
			out[i] = Resolved{Field: s.Field, Key: s.Current}
			continue
		}
		a, err := media.ConfirmField(ctx, m.Media, adminUploader(adminID), s.Field, s.Token, media.VisibilityPublic)
		if err != nil {
			return nil, err
		}
		id := a.ID
		out[i] = Resolved{Field: s.Field, Key: a.ObjectKey, AssetID: &id}
	}
	return out, nil
}

func HasNew(rs ...Resolved) bool {
	return slices.ContainsFunc(rs, func(r Resolved) bool { return r.AssetID != nil })
}

func After(old []uuid.UUID, rs ...Resolved) []uuid.UUID {
	out := make([]uuid.UUID, len(rs))
	for i, r := range rs {
		out[i] = old[i]
		if r.AssetID != nil {
			out[i] = *r.AssetID
		}
	}
	return out
}
