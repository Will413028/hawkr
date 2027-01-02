package kyc

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	sellertext "github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func issueField(i int, name string) string { return fmt.Sprintf("Issues[%d].%s", i, name) }

func validateIssues(in []model.KYCIssue) ([]model.KYCIssue, error) {
	if len(in) == 0 {
		return nil, apperr.ForUser(apperr.KindInvalidInput, sellertext.KycIssuesRequired()).On("Issues")
	}
	fields, codes := model.KYCFieldNames(), model.KYCIssueCodeValues()
	out := make([]model.KYCIssue, len(in))
	for i, issue := range in {
		if !slices.Contains(fields, issue.Field) {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "unknown issue field").On(issueField(i, "Field"))
		}
		if !slices.Contains(codes, issue.Code) {
			return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "unknown issue code").On(issueField(i, "Code"))
		}
		message := strings.TrimSpace(issue.Message)
		if n := utf8.RuneCountInString(message); n < 1 || n > model.MaxKYCIssueMessage {
			return nil, apperr.ForUser(apperr.KindInvalidInput, sellertext.KycIssueMessageLength(sellertext.KycIssueMessageLengthArgs{Max: model.MaxKYCIssueMessage})).On(issueField(i, "Message"))
		}
		asset := strings.TrimSpace(issue.DocumentAssetID)
		if asset != "" {
			id, err := uuid.Parse(asset)
			if err != nil {
				return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "document ID is invalid").On(issueField(i, "DocumentAssetID"))
			}
			asset = id.String()
		}
		isDocument := model.IsDocumentField(issue.Field)
		switch {
		case asset != "" && !isDocument:
			return nil, apperr.ForUser(apperr.KindInvalidInput, sellertext.KycIssueDocumentFieldOnly()).On(issueField(i, "DocumentAssetID"))
		case isDocument && asset != "" && model.IssueAssetForbidden(issue.Code):
			return nil, apperr.ForUser(apperr.KindInvalidInput, sellertext.KycIssueMissingNoDocument()).On(issueField(i, "DocumentAssetID"))
		case isDocument && asset == "" && model.IssueAssetRequired(issue.Code):
			return nil, apperr.ForUser(apperr.KindInvalidInput, sellertext.KycIssueDocumentRequired()).On(issueField(i, "DocumentAssetID"))
		}
		out[i] = model.KYCIssue{Field: issue.Field, DocumentAssetID: asset, Code: issue.Code, Message: message}
	}
	return out, nil
}

func checkIssuesAgainstApplication(issues []model.KYCIssue, sellerType model.KYCSellerType, docs []store.SellerKycDocument) error {
	for i, issue := range issues {
		if !slices.Contains(model.IssuableFields(sellerType), issue.Field) {
			return apperr.ForUser(apperr.KindInvalidInput, sellertext.KycIssueFieldNotApplicable()).On(issueField(i, "Field"))
		}
		if issue.DocumentAssetID == "" {
			continue
		}
		onApplication := slices.ContainsFunc(docs, func(d store.SellerKycDocument) bool { return d.AssetID.String() == issue.DocumentAssetID })
		if !onApplication {
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "the document is not the current one for this field").On(issueField(i, "DocumentAssetID"))
		}
	}
	return nil
}

func insertIssues(ctx context.Context, q *store.Queries, reviewID uuid.UUID, issues []model.KYCIssue) error {
	for i, issue := range issues {
		params := store.InsertKYCReviewIssueParams{
			IssueID: uuid.NewV7(), ReviewID: reviewID, Position: int32(i), //nolint:gosec // 請求的問題數有上限
			Field: issue.Field, Code: string(issue.Code), Message: issue.Message,
		}
		if issue.DocumentAssetID != "" {
			id, err := ids.Parse[ids.AssetID](issue.DocumentAssetID)
			if err != nil {
				return err
			}
			params.DocumentAssetID = &id
		}
		if err := q.InsertKYCReviewIssue(ctx, params); err != nil {
			return err
		}
	}
	return nil
}

func toIssue(row store.SellerKycReviewIssue) model.KYCIssue {
	return model.KYCIssue{Field: row.Field, DocumentAssetID: assetText(row.DocumentAssetID), Code: model.KYCIssueCode(row.Code), Message: row.Message}
}

func issuesByReview(rows []store.SellerKycReviewIssue) map[uuid.UUID][]model.KYCIssue {
	out := map[uuid.UUID][]model.KYCIssue{}
	for _, row := range rows {
		out[row.ReviewID] = append(out[row.ReviewID], toIssue(row))
	}
	return out
}

func pendingRejection(reviews []store.SellerKycReview) *store.SellerKycReview {
	i := len(reviews) - 1
	if i < 0 || reviews[i].Action != string(model.ReviewReject) {
		return nil
	}
	return &reviews[i]
}

func outstandingIssues(reviews []store.SellerKycReview, rows []store.SellerKycReviewIssue) []model.KYCIssue {
	out := []model.KYCIssue{}
	r := pendingRejection(reviews)
	if r == nil {
		return out
	}
	for _, row := range rows {
		if row.ReviewID == r.ReviewID && row.ResolvedAt == nil {
			out = append(out, toIssue(row))
		}
	}
	return out
}

func assetText(id *ids.AssetID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func sortedAssetTexts(docs []store.SellerKycDocument) []string {
	out := make([]string, 0, len(docs))
	for _, d := range docs {
		out = append(out, d.AssetID.String())
	}
	slices.Sort(out)
	return out
}

func issueResolved(field, assetID string, changed map[string]bool, before, after []store.SellerKycDocument) bool {
	switch {
	case !model.IsDocumentField(field):
		return changed[field]
	case assetID != "":
		return !slices.ContainsFunc(after, func(d store.SellerKycDocument) bool { return d.AssetID.String() == assetID })
	default:
		return !slices.Equal(sortedAssetTexts(before), sortedAssetTexts(after))
	}
}

func resolveIssues(ctx context.Context, q *store.Queries, applicationID uuid.UUID, now time.Time, diff draftDiff, docsBefore, docsAfter []store.SellerKycDocument) error {
	open, err := q.UnresolvedKYCReviewIssues(ctx, applicationID)
	if err != nil || len(open) == 0 {
		return err
	}
	var resolved []uuid.UUID
	for _, issue := range open {
		if issueResolved(issue.Field, assetText(issue.DocumentAssetID), diff.fields, docsBefore, docsAfter) {
			resolved = append(resolved, issue.IssueID)
		}
	}
	if len(resolved) == 0 {
		return nil
	}
	return q.ResolveKYCReviewIssues(ctx, store.ResolveKYCReviewIssuesParams{IssueIds: resolved, Now: now})
}
