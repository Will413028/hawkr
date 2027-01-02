package account

import (
	"context"
	"fmt"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

const (
	defaultAccountPageSize = 10
	maxAccountPageSize     = 100
)

func (m *Service) ListAccounts(ctx context.Context, in model.ListAccountsInput) (model.AccountPage, error) {
	size, err := pagination.PageSize(in.Size, defaultAccountPageSize, maxAccountPageSize)
	if err != nil {
		return model.AccountPage{}, err
	}
	in.Size = size
	if in.Filter.Role != "" && in.Filter.Role != model.RoleSeller {
		return model.AccountPage{}, fmt.Errorf("identity：未知的角色 %q", in.Filter.Role)
	}
	var accountID *ids.AccountID
	if q := strings.TrimSpace(in.Filter.Query); q != "" {
		id, ok := accountIDQuery(q)
		if !ok {
			return model.AccountPage{}, nil
		}
		accountID = &id
	}
	email := strings.ToLower(strings.TrimSpace(in.Filter.Email))
	var owner *ids.AccountID
	if !in.Filter.Owner.IsZero() {
		owner = &in.Filter.Owner
	}
	params := store.ListAccountsParams{Role: string(in.Filter.Role), AccountID: ids.UUIDPtr(accountID), Email: email, OwnerID: ids.UUIDPtr(owner), MaxRows: in.Size + 1}
	if in.After != nil {
		params.HasCursor, params.AfterCreated, params.AfterID = true, in.After.CreatedAt, in.After.ID.UUID()
	}
	q := m.q(ctx)
	rows, err := q.ListAccounts(ctx, params)
	if err != nil {
		return model.AccountPage{}, fmt.Errorf("identity：列出帳號：%w", err)
	}
	total, err := q.CountAccounts(ctx, store.CountAccountsParams{Role: string(in.Filter.Role), AccountID: params.AccountID, Email: email, OwnerID: params.OwnerID})
	if err != nil {
		return model.AccountPage{}, fmt.Errorf("identity：計算帳號數：%w", err)
	}
	page := model.AccountPage{Total: total}
	if len(rows) > int(in.Size) {
		rows = rows[:in.Size]
		last := rows[len(rows)-1]
		page.Next = &model.AccountCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	accountIDs := make([]ids.AccountID, len(rows))
	for i, r := range rows {
		accountIDs[i] = r.ID
	}
	accounts, err := m.Accounts(ctx, accountIDs)
	if err != nil {
		return model.AccountPage{}, err
	}
	byID := make(map[ids.AccountID]model.Account, len(accounts))
	for _, a := range accounts {
		byID[a.ID] = a
	}
	for _, r := range rows {
		page.Accounts = append(page.Accounts, byID[r.ID])
	}
	return page, nil
}

func accountIDQuery(q string) (ids.AccountID, bool) {
	id, err := ids.Parse[ids.AccountID](q)
	return id, err == nil && len(q) == 36 && !id.IsZero()
}
