package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (m *Service) Admin(ctx context.Context, id ids.AdminID) (model.Admin, error) {
	a, err := m.q(ctx).GetAdmin(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Admin{}, apperr.ForUser(apperr.KindNotFound, text.IdentityAdminNotFound(uitext.LocaleFrom(ctx), text.IdentityAdminNotFoundArgs{Id: id.String()}))
	}
	if err != nil {
		return model.Admin{}, fmt.Errorf("identity：讀取管理員：%w", err)
	}
	return model.Admin{ID: a.ID, Email: a.Email}, nil
}

const (
	defaultAdminPageSize = 20
	maxAdminPageSize     = 100
)

func (m *Service) ListAdmins(ctx context.Context, in model.ListAdminsInput) (model.AdminPage, error) {
	size, err := pagination.PageSize(in.Size, defaultAdminPageSize, maxAdminPageSize)
	if err != nil {
		return model.AdminPage{}, err
	}
	params := store.ListAdminsParams{MaxRows: size + 1}
	if in.After != nil {
		params.HasCursor, params.AfterCreated, params.AfterID = true, in.After.CreatedAt, in.After.ID.UUID()
	}
	rows, err := m.q(ctx).ListAdmins(ctx, params)
	if err != nil {
		return model.AdminPage{}, fmt.Errorf("identity：列出管理員：%w", err)
	}
	var page model.AdminPage
	if len(rows) > int(size) {
		rows = rows[:size]
		last := rows[len(rows)-1]
		page.Next = &model.AdminCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	for _, row := range rows {
		page.Admins = append(page.Admins, model.Admin{ID: row.ID, Email: row.Email})
	}
	return page, nil
}

func (m *Service) Admins(ctx context.Context, adminIDs []ids.AdminID) (map[ids.AdminID]model.Admin, error) {
	admins := make(map[ids.AdminID]model.Admin, len(adminIDs))
	if len(adminIDs) == 0 {
		return admins, nil
	}
	rows, err := m.q(ctx).AdminsByIDs(ctx, ids.UUIDs(adminIDs))
	if err != nil {
		return nil, fmt.Errorf("identity：批次讀取管理員：%w", err)
	}
	for _, row := range rows {
		admins[row.ID] = model.Admin{ID: row.ID, Email: row.Email}
	}
	return admins, nil
}

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Now    func() time.Time
	Logger *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (m *Service) q(ctx context.Context) *store.Queries { return store.New(m.d.DB.Conn(ctx)) }

func (m *Service) IDBySubject(ctx context.Context, subject string) (ids.AdminID, bool, error) {
	row, err := m.q(ctx).ResolveAdmin(ctx, subject)
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.AdminID{}, false, nil
	}
	if err != nil {
		return ids.AdminID{}, false, fmt.Errorf("identity：讀取管理員：%w", err)
	}
	return row.ID, true, nil
}
