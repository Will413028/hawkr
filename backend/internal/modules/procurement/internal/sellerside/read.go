package sellerside

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/refimage"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

func (s Service) List(ctx context.Context, storeID ids.StoreID, pageSize int32, pageToken string) (model.SellerPublicationPage, error) {
	if err := s.check(); err != nil {
		return model.SellerPublicationPage{}, err
	}
	pageSize, err := pagination.PageSize(pageSize, DefaultPageSize, MaxPageSize)
	if err != nil {
		return model.SellerPublicationPage{}, err
	}
	params := store.ListSellerPublicationViewsParams{StoreID: storeID, PageSize: pageSize + 1}
	if pageToken != "" {
		t, ok := quote.DecodeToken[ids.RfqPublicationID](quote.TokenSellerPublications, pageToken)
		if !ok {
			return model.SellerPublicationPage{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "page_token is not a valid page token").On("page_token")
		}
		after, id := time.UnixMicro(t.CreatedAt).UTC(), t.ID
		params.AfterPublishedAt, params.AfterID = &after, ids.UUIDPtr(&id)
	}
	var out model.SellerPublicationPage
	err = s.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		if err := s.authorize(ctx, storeID); err != nil {
			return err
		}
		q := store.New(s.DB.Conn(ctx))
		rows, err := q.ListSellerPublicationViews(ctx, params)
		if err != nil {
			return fmt.Errorf("sellerside：列出詢價：%w", err)
		}
		more := len(rows) > int(pageSize)
		if more {
			rows = rows[:pageSize]
		}
		publicationIDs := make([]ids.RfqPublicationID, len(rows))
		for i, r := range rows {
			publicationIDs[i] = r.ProcurementRfqPublication.ID
		}
		states, err := q.ListSellerResponseStates(ctx, store.ListSellerResponseStatesParams{StoreID: storeID, PublicationIds: ids.UUIDs(publicationIDs)})
		if err != nil {
			return fmt.Errorf("sellerside：讀取回價狀態：%w", err)
		}
		byPublication := make(map[ids.RfqPublicationID]store.ListSellerResponseStatesRow, len(states))
		for _, st := range states {
			byPublication[st.PublicationID] = st
		}
		requestIDs := make([]ids.ProcurementRequestID, len(rows))
		for i, r := range rows {
			requestIDs[i] = r.ProcurementRfqPublication.RequestID
		}
		activeIDs, err := q.ListActiveAcceptanceRequests(ctx, ids.UUIDs(requestIDs))
		if err != nil {
			return fmt.Errorf("sellerside：讀取需求的成交：%w", err)
		}
		activeAcceptance := make(map[ids.ProcurementRequestID]bool, len(activeIDs))
		for _, id := range activeIDs {
			activeAcceptance[id] = true
		}
		current, err := currentRevisions(ctx, q, requestIDs)
		if err != nil {
			return err
		}
		closed, err := closedRequests(ctx, q, requestIDs)
		if err != nil {
			return err
		}
		mine, err := storeAcceptances(ctx, q, storeID, publicationIDs)
		if err != nil {
			return err
		}
		now := s.Now()
		images := make([][]model.ReferenceImage, 0, len(rows))
		for _, r := range rows {
			v, err := newView(r.ProcurementRfqPublication, r.ProcurementRfqPublicationApproval, r.ProcurementRequestRevision, r.RequesterGone)
			if err != nil {
				return err
			}
			changed, err := v.requestChanged(current)
			if err != nil {
				return err
			}
			item := model.SellerPublicationItem{Summary: v.summary(), Payload: v.payload, Acceptance: mine[v.pub.ID]}
			images = append(images, item.Payload.ReferenceImages)
			facts := closureFacts{RequesterDeleted: v.requesterGone, RequestClosed: closed[v.pub.RequestID], DeadlinePassed: deadlinePassed(v.payload, now), ActiveAcceptance: activeAcceptance[v.pub.RequestID], RequestChanged: changed}
			if st, ok := byPublication[v.pub.ID]; ok {
				facts.Declined = st.WriteClosedAt != nil
				if st.LatestVersion > 0 && st.ValidUntil != nil {
					status := quote.VersionStatus(st.LatestVersion, st.LatestVersion, st.WithdrawnVersion, *st.ValidUntil, now)
					item.LatestResponseStatus = &status
				}
			}
			item.WriteClosedReason = facts.cause()
			out.Items = append(out.Items, item)
		}
		if err := refimage.Fill(ctx, q, images...); err != nil {
			return err
		}
		if more {
			last := rows[len(rows)-1].ProcurementRfqPublication
			out.NextPageToken = quote.EncodeToken(quote.TokenSellerPublications, last.PublishedAt, last.ID)
		}
		return nil
	})
	return out, err
}

func (s Service) Get(ctx context.Context, storeID ids.StoreID, publicationID ids.RfqPublicationID) (model.SellerPublicationDetail, error) {
	if err := s.check(); err != nil {
		return model.SellerPublicationDetail{}, err
	}
	var out model.SellerPublicationDetail
	err := s.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		if err := s.authorize(ctx, storeID); err != nil {
			return err
		}
		q := store.New(s.DB.Conn(ctx))
		v, err := loadView(ctx, q, storeID, publicationID)
		if err != nil {
			return err
		}
		out = model.SellerPublicationDetail{Summary: v.summary(), Payload: v.payload}
		if err := refimage.Fill(ctx, q, out.Payload.ReferenceImages); err != nil {
			return err
		}
		mine, err := storeAcceptances(ctx, q, storeID, []ids.RfqPublicationID{publicationID})
		if err != nil {
			return err
		}
		out.Acceptance = mine[publicationID]
		active, err := q.HasActiveAcceptance(ctx, v.pub.RequestID)
		if err != nil {
			return fmt.Errorf("sellerside：讀取需求 %s 的成交：%w", v.pub.RequestID, err)
		}
		current, err := currentRevisions(ctx, q, []ids.ProcurementRequestID{v.pub.RequestID})
		if err != nil {
			return err
		}
		changed, err := v.requestChanged(current)
		if err != nil {
			return err
		}
		closed, err := closedRequests(ctx, q, []ids.ProcurementRequestID{v.pub.RequestID})
		if err != nil {
			return err
		}
		facts := closureFacts{RequesterDeleted: v.requesterGone, RequestClosed: closed[v.pub.RequestID], DeadlinePassed: deadlinePassed(v.payload, s.Now()), ActiveAcceptance: active, RequestChanged: changed}
		resp, err := q.GetSellerResponse(ctx, store.GetSellerResponseParams{PublicationID: publicationID, StoreID: storeID})
		if errors.Is(err, pgx.ErrNoRows) {
			out.WriteClosedReason = facts.cause()
			return nil
		}
		if err != nil {
			return fmt.Errorf("sellerside：讀取回價身分列：%w", err)
		}
		facts.Declined = resp.WriteClosedAt != nil
		out.WriteClosedReason = facts.cause()
		if resp.LatestVersion == 0 {
			return nil
		}
		latest, err := q.GetSellerResponseVersion(ctx, store.GetSellerResponseVersionParams{SellerResponseID: resp.ID, Version: resp.LatestVersion})
		if err != nil {
			return fmt.Errorf("sellerside：讀取回價 %s 的版本 %d：%w", resp.ID, resp.LatestVersion, err)
		}
		lv, err := versionOf(resp, latest, v.payload, s.Now())
		if err != nil {
			return err
		}
		out.Latest = &lv
		return nil
	})
	return out, err
}

func closedRequests(ctx context.Context, q *store.Queries, requestIDs []ids.ProcurementRequestID) (map[ids.ProcurementRequestID]bool, error) {
	deleted, err := q.ListDeletedConversationRequests(ctx, ids.UUIDs(requestIDs))
	if err != nil {
		return nil, fmt.Errorf("sellerside：讀取需求的對話：%w", err)
	}
	out := make(map[ids.ProcurementRequestID]bool, len(deleted))
	for _, id := range deleted {
		out[id] = true
	}
	return out, nil
}
