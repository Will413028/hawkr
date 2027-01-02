package profile

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/phone"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB             *db.DB
	Media          model.Media
	Now            func() time.Time
	NicknameNumber func() int
	NewID          func() uuid.UUID
	Logger         *slog.Logger
}

type Service struct {
	deps Deps
}

func New(deps Deps) *Service {
	if deps.NicknameNumber == nil {
		deps.NicknameNumber = func() int {
			count, err := rand.Int(rand.Reader, big.NewInt(10000))
			if err != nil {
				panic(err)
			}
			return int(count.Int64())
		}
	}
	return &Service{deps: deps}
}

func (service *Service) Create(ctx context.Context, accountID ids.AccountID, suggested string) error {
	if err := model.NonNil(accountID); err != nil {
		return err
	}
	name := strings.TrimSpace(suggested)
	if name == "" {
		name = fmt.Sprintf("Hawkr 用戶%04d", service.deps.NicknameNumber())
	}
	if utf8.RuneCountInString(name) > 100 {
		name = string([]rune(name)[:100])
	}
	_, err := store.New(service.deps.DB.Conn(ctx)).CreateBuyer(ctx, store.CreateBuyerParams{
		BuyerID:     ids.New[ids.BuyerID](service.deps.NewID),
		AccountID:   accountID,
		DisplayName: &name,
		CreatedAt:   service.deps.Now().UTC(),
	})
	if err != nil {
		return model.Error(ctx, fmt.Errorf("buyer：建立買家：%w", err))
	}
	return nil
}

func (service *Service) Profile(ctx context.Context, id ids.AccountID) (model.Profile, error) {
	if err := model.NonNil(id); err != nil {
		return model.Profile{}, err
	}
	buyerRow, err := store.New(service.deps.DB.Conn(ctx)).Current(ctx, id)
	if err != nil {
		return model.Profile{}, model.Error(ctx, err)
	}
	return stint.Profile(buyerRow), nil
}

func (service *Service) CurrentBuyerID(ctx context.Context, accountID ids.AccountID) (ids.BuyerID, error) {
	if err := model.NonNil(accountID); err != nil {
		return ids.BuyerID{}, err
	}
	id, err := store.New(service.deps.DB.Conn(ctx)).CurrentBuyerID(ctx, accountID)
	if err != nil {
		return ids.BuyerID{}, model.Error(ctx, err)
	}
	return id, nil
}

func (service *Service) CurrentBuyerIDsByAccounts(ctx context.Context, accountIDs []ids.AccountID) (map[ids.AccountID]ids.BuyerID, error) {
	rows, err := store.New(service.deps.DB.Conn(ctx)).CurrentBuyerIDs(ctx, ids.UUIDs(accountIDs))
	if err != nil {
		return nil, model.Error(ctx, err)
	}
	out := make(map[ids.AccountID]ids.BuyerID, len(rows))
	for _, row := range rows {
		out[row.AccountID] = row.BuyerID
	}
	return out, nil
}

func (service *Service) ProfileByBuyerID(ctx context.Context, id ids.BuyerID) (model.Profile, error) {
	if err := model.Positive(id); err != nil {
		return model.Profile{}, err
	}
	buyerRow, err := store.New(service.deps.DB.Conn(ctx)).ByID(ctx, id)
	if err == nil && (buyerRow.Status == string(model.Closed) || buyerRow.PiiClearedAt != nil) {
		return model.Profile{}, apperr.ForUser(apperr.KindNotFound, text.BuyerClosed(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return model.Profile{}, model.Error(ctx, err)
	}
	return stint.Profile(buyerRow), nil
}

func (service *Service) RequireActive(ctx context.Context, id ids.BuyerID) error {
	return stint.RequireActive(ctx, store.New(service.deps.DB.Conn(ctx)), id)
}

func (service *Service) RequireNotClosed(ctx context.Context, id ids.BuyerID) error {
	return stint.RequireNotClosed(ctx, store.New(service.deps.DB.Conn(ctx)), id)
}

func (service *Service) LockActive(ctx context.Context, id ids.BuyerID) error {
	if err := model.Positive(id); err != nil {
		return err
	}
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("buyer：LockActive 必須在 transaction 內呼叫")
	}
	return stint.RequireActiveShared(ctx, store.New(service.deps.DB.Conn(ctx)), id)
}

func (service *Service) LockExisting(ctx context.Context, buyerIDs []ids.BuyerID) ([]ids.BuyerID, error) {
	if err := model.BatchIDs(buyerIDs); err != nil {
		return nil, err
	}
	if _, ok := db.TxFrom(ctx); !ok {
		return nil, errors.New("buyer：LockExisting 必須在 transaction 內呼叫")
	}
	existing, err := store.New(service.deps.DB.Conn(ctx)).LockExistingShared(ctx, ids.UUIDs(buyerIDs))
	if err != nil {
		return nil, fmt.Errorf("buyer：鎖定買家：%w", err)
	}
	return existing, nil
}

func (service *Service) ClosedByAccount(ctx context.Context, accountID ids.AccountID) (closed bool, err error) {
	if err := model.NonNil(accountID); err != nil {
		return false, err
	}
	row, err := store.New(service.deps.DB.Conn(ctx)).BuyerStateByAccount(ctx, accountID)
	if err != nil {
		return false, model.Error(ctx, err)
	}
	return stint.Closed(row.Status, row.PiiClearedAt), nil
}

func (service *Service) AccountIDByBuyerID(ctx context.Context, id ids.BuyerID) (ids.AccountID, error) {
	if err := model.Positive(id); err != nil {
		return ids.AccountID{}, err
	}
	row, err := store.New(service.deps.DB.Conn(ctx)).ByID(ctx, id)
	if err != nil {
		return ids.AccountID{}, model.Error(ctx, err)
	}
	return row.AccountID, nil
}

func (service *Service) ListLiveAccounts(ctx context.Context, afterBuyerID ids.BuyerID, limit int) ([]model.AccountRef, error) {
	if limit < 1 || limit > model.MaxLiveAccountsPage {
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid buyer page parameters")
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).ListLiveAccounts(ctx, store.ListLiveAccountsParams{AfterBuyerID: afterBuyerID, PageSize: int32(limit)}) //nolint:gosec // 上面已限制在 1 到 1000
	if err != nil {
		return nil, err
	}
	out := make([]model.AccountRef, len(rows))
	for i, r := range rows {
		out[i] = model.AccountRef{BuyerID: r.BuyerID, AccountID: r.AccountID}
	}
	return out, nil
}

func (service *Service) BatchDisplay(ctx context.Context, buyerIDs []ids.BuyerID) ([]model.Display, error) {
	if err := model.BatchIDs(buyerIDs); err != nil {
		return nil, err
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).BatchDisplay(ctx, ids.UUIDs(buyerIDs))
	if err != nil {
		return nil, err
	}
	result := make([]model.Display, 0, len(rows))
	for _, row := range rows {
		if row.Deleted {
			row.DisplayName = nil
			row.Avatar = nil
			row.AvatarAssetID = nil
		}
		result = append(result, model.Display{
			BuyerID:       row.BuyerID,
			DisplayName:   row.DisplayName,
			Avatar:        row.Avatar,
			AvatarAssetID: row.AvatarAssetID,
			Deleted:       row.Deleted,
		})
	}
	return result, err
}

func (service *Service) References(ctx context.Context, accountIDs []ids.AccountID, buyerIDs []ids.BuyerID) ([]model.Reference, error) {
	rows, err := store.New(service.deps.DB.Conn(ctx)).References(ctx, store.ReferencesParams{AccountIds: ids.UUIDs(accountIDs), BuyerIds: ids.UUIDs(buyerIDs)})
	if err != nil {
		return nil, err
	}
	result := make([]model.Reference, len(rows))
	for i, row := range rows {
		result[i] = model.Reference{BuyerID: row.BuyerID, AccountID: row.AccountID}
		if row.DisplayName != nil {
			result[i].DisplayName = *row.DisplayName
		}
	}
	return result, nil
}

func (service *Service) BatchMeta(ctx context.Context, buyerIDs []ids.BuyerID) ([]model.Profile, error) {
	if err := model.BatchIDs(buyerIDs); err != nil {
		return nil, err
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).BatchProfiles(ctx, ids.UUIDs(buyerIDs))
	if err != nil {
		return nil, err
	}
	result := make([]model.Profile, 0, len(rows))
	for _, row := range rows {
		result = append(result, stint.Profile(row))
	}
	return result, err
}

func (service *Service) ResolvePrincipals(ctx context.Context, buyerIDs []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	if err := model.BatchIDs(buyerIDs); err != nil {
		return nil, err
	}
	rows, err := store.New(service.deps.DB.Conn(ctx)).Principals(ctx, ids.UUIDs(buyerIDs))
	if err != nil {
		return nil, err
	}
	result := map[ids.BuyerID]ids.AccountID{}
	for _, row := range rows {
		result[row.BuyerID] = row.AccountID
	}
	return result, err
}

func (service *Service) BuyerIDsByAccount(ctx context.Context, id ids.AccountID) ([]ids.BuyerID, error) {
	if err := model.NonNil(id); err != nil {
		return nil, err
	}
	result, err := store.New(service.deps.DB.Conn(ctx)).BuyerIDs(ctx, id)
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (service *Service) StatsForAdmin(ctx context.Context) (model.AdminStats, error) {
	count, err := store.New(service.deps.DB.Conn(ctx)).Stats(ctx)
	return model.AdminStats{Total: count}, err
}

func Validate(l uitext.Locale, input *model.UpdateProfileInput, now time.Time) error {
	if input.DisplayName != nil {
		name := strings.TrimSpace(*input.DisplayName)
		if name == "" || utf8.RuneCountInString(name) > 100 {
			return apperr.ForUser(apperr.KindInvalidInput, text.BuyerDisplayNameInvalid(l)).On("DisplayName")
		}
		input.DisplayName = &name
	}
	if input.Gender != nil && *input.Gender != "" && *input.Gender != model.Male && *input.Gender != model.Female && *input.Gender != model.Other {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "invalid gender").On("Gender")
	}
	if input.Phone != nil {
		normalized := phone.NormalizeToLocal(*input.Phone)
		if normalized != "" && !phone.Valid(normalized) {
			return apperr.ForUser(apperr.KindInvalidInput, text.BuyerPhoneInvalid(l)).On("Phone")
		}
		input.Phone = &normalized
	}
	if input.BirthDate != nil && !input.BirthDate.IsZero() && (input.BirthDate.Year() < 1 || input.BirthDate.After(now)) {
		return apperr.ForUser(apperr.KindInvalidInput, text.BuyerBirthDateInvalid(l)).On("BirthDate")
	}
	for _, value := range []*string{input.City, input.Job} {
		if value != nil && utf8.RuneCountInString(*value) > 100 {
			return apperr.ForUser(apperr.KindInvalidInput, text.BuyerFieldTooLong(l))
		}
	}
	return nil
}

func nullableText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (service *Service) UpdateProfile(ctx context.Context, input model.UpdateProfileInput) (model.Profile, error) {
	if err := model.Positive(input.BuyerID); err != nil {
		return model.Profile{}, err
	}
	if input.ExpectedVersion <= 0 {
		return model.Profile{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version is required").On("ExpectedVersion")
	}
	var hasAvatar bool
	var avatarToken string
	if input.AvatarStagedToken != nil && *input.AvatarStagedToken != "" {
		if strings.TrimSpace(*input.AvatarStagedToken) == "" {
			return model.Profile{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "an image is required").On("AvatarStagedToken")
		}
		hasAvatar = true
		avatarToken = strings.TrimSpace(*input.AvatarStagedToken)
	}

	var updated store.BuyerBuyer
	err := service.deps.DB.InTx(ctx, func(ctx context.Context) error {
		queries := store.New(service.deps.DB.Conn(ctx))
		current, err := stint.Require(ctx, queries, input.BuyerID, false)
		if err != nil {
			return err
		}
		if current.Version != input.ExpectedVersion {
			return apperr.DeveloperOnly(apperr.KindVersionConflict, "the buyer profile was modified")
		}
		merged, textChanged, err := service.mergeChecked(ctx, stint.Profile(current), input)
		if err != nil {
			return err
		}
		if !textChanged && !hasAvatar {
			updated = current
			return nil
		}

		row := current
		version := input.ExpectedVersion
		now := service.deps.Now().UTC()
		if textChanged {
			var birthDate pgtype.Date
			if merged.BirthDate != nil {
				birthDate = pgtype.Date{Time: *merged.BirthDate, Valid: true}
			}
			var genderStr *string
			if merged.Gender != nil {
				s := string(*merged.Gender)
				genderStr = &s
			}
			row, err = queries.UpdateProfile(ctx, store.UpdateProfileParams{
				BuyerID:     input.BuyerID,
				DisplayName: &merged.DisplayName,
				Phone:       merged.Phone,
				Gender:      genderStr,
				BirthDate:   birthDate,
				City:        merged.City,
				Job:         merged.Job,
				UpdatedAt:   now,
				Version:     version,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.DeveloperOnly(apperr.KindVersionConflict, "the buyer profile was modified")
			}
			if err != nil {
				return err
			}
			version = row.Version
		}

		if hasAvatar {
			asset, err := media.ConfirmField(ctx, service.deps.Media, media.Uploader{AccountID: current.AccountID}, "AvatarStagedToken", avatarToken, media.VisibilityPublic)
			if err != nil {
				return err
			}
			row, err = queries.UpdateAvatar(ctx, store.UpdateAvatarParams{
				BuyerID:       input.BuyerID,
				Avatar:        &asset.ObjectKey,
				AvatarAssetID: &asset.ID,
				UpdatedAt:     now,
				Version:       version,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.DeveloperOnly(apperr.KindVersionConflict, "the buyer profile was modified")
			}
			if err != nil {
				return err
			}
			if retired := media.RetiredAssets(media.AssetIDs(current.AvatarAssetID), []ids.AssetID{asset.ID}); len(retired) > 0 {
				if err := service.deps.Media.MarkDeleted(ctx, retired); err != nil {
					return err
				}
			}
		}

		updated = row
		return nil
	})
	if err != nil {
		return model.Profile{}, model.Error(ctx, err)
	}
	return stint.Profile(updated), nil
}

func (service *Service) mergeChecked(ctx context.Context, before model.Profile, input model.UpdateProfileInput) (model.Profile, bool, error) {
	candidate := before
	if input.DisplayName != nil {
		candidate.DisplayName = *input.DisplayName
	}
	if input.Phone != nil {
		candidate.Phone = nullableText(*input.Phone)
	}
	if input.Gender != nil {
		g := model.Gender(strings.TrimSpace(string(*input.Gender)))
		if g == "" {
			candidate.Gender = nil
		} else {
			candidate.Gender = &g
		}
	}
	if input.City != nil {
		candidate.City = nullableText(*input.City)
	}
	if input.Job != nil {
		candidate.Job = nullableText(*input.Job)
	}
	if input.BirthDate != nil {
		if input.BirthDate.IsZero() {
			candidate.BirthDate = nil
		} else {
			candidate.BirthDate = input.BirthDate
		}
	}
	mergedInput := model.UpdateProfileInput{
		DisplayName: &candidate.DisplayName,
		Phone:       candidate.Phone,
		Gender:      candidate.Gender,
		BirthDate:   candidate.BirthDate,
		City:        candidate.City,
		Job:         candidate.Job,
	}
	now := service.deps.Now().UTC()
	if err := Validate(uitext.LocaleFrom(ctx), &mergedInput, now); err != nil {
		return model.Profile{}, false, err
	}
	candidate.DisplayName = *mergedInput.DisplayName
	if mergedInput.Phone != nil {
		candidate.Phone = nullableText(*mergedInput.Phone)
	}

	textChanged := before.DisplayName != candidate.DisplayName ||
		!equalNullableString(before.Phone, candidate.Phone) ||
		!equalGender(before.Gender, candidate.Gender) ||
		!equalNullableString(before.City, candidate.City) ||
		!equalNullableString(before.Job, candidate.Job) ||
		!equalBirthDate(before.BirthDate, candidate.BirthDate)

	return candidate, textChanged, nil
}

func equalNullableString(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func equalGender(a, b *model.Gender) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func equalBirthDate(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func AccountLookup(database *db.DB) func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return func(ctx context.Context, buyerIDs []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
		rows, err := store.New(database.Conn(ctx)).AccountIDsByBuyerIDs(ctx, ids.UUIDs(buyerIDs))
		if err != nil {
			return nil, err
		}
		out := make(map[ids.BuyerID]ids.AccountID, len(rows))
		for _, row := range rows {
			out[row.BuyerID] = row.AccountID
		}
		return out, nil
	}
}
