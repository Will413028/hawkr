package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
)

const (
	devSeedAdminSubject = "dev_ops"
	devSeedProductTitle = "檢舉種子商品"
)

var devSeedCategoryID = ids.MustParse[ids.CategoryID]("01a21000-8800-79f0-854d-09f50d6a2ba8")

func seedDevReports(ctx context.Context, c *sellerCommand, out io.Writer) error {
	adminID, found, err := c.Identity.AdminIDOfSubject(ctx, devSeedAdminSubject)
	if err != nil {
		return err
	}
	shared := assembly.New(assembly.Resources{
		CoreResources: c.Resources,
		Images:        llm.DisabledImage(), ImageMaxConcurrent: 1,
		Push: fcm.NewFakeSender(fcm.NewFake(c.Logger)), Mail: resend.NewFakeSender(resend.NewFake(c.Logger)),
		SuppressionKeys: notification.SuppressionKeys{Current: []byte(devSuppressionKey)},
	})
	for _, account := range []ids.AccountID{devSeedBuyerAccountA, devSeedBuyerAccountB} {
		if _, err := shared.Buyer.Profile(ctx, account); apperr.KindOf(err) == apperr.KindNotFound {
			found = false
		} else if err != nil {
			return err
		}
	}
	if !found {
		_, err = fmt.Fprintf(out, "沒有寫入檢舉種子：缺種子買家或管理員 %s（先匯入 01-account.sql）\n", devSeedAdminSubject)
		return err
	}
	serve := assembly.NewServe(shared, assembly.ServeResources{AssistantModel: llm.NewFakeModel(llm.NewFake())})
	defer func() { _ = serve.Assistant.Shutdown(context.WithoutCancel(ctx)) }()

	if err := seedDevStoreLogos(ctx, shared); err != nil {
		return fmt.Errorf("寫入種子店家 logo：%w", err)
	}
	productID, err := seedDevProduct(ctx, shared)
	if err != nil {
		return fmt.Errorf("寫入種子商品：%w", err)
	}
	if err := seedDevReport(ctx, shared, serve.Moderation, devSeedBuyerAccountA, moderation.Target{Kind: moderation.TargetProduct, ContentID: productID.UUID()}, policy.MisleadingInfo, "商品標示與實物不符。", nil); err != nil {
		return fmt.Errorf("寫入種子商品檢舉：%w", err)
	}
	var caseID ids.CaseID
	if err := seedDevReport(ctx, shared, serve.Moderation, devSeedBuyerAccountB, moderation.Target{Kind: moderation.TargetStore, StoreID: devSeedStoreA}, policy.Fraud, "店家要求場外匯款。", &caseID); err != nil {
		return fmt.Errorf("寫入種子店家檢舉：%w", err)
	}
	requestID := uuid.NewV7()
	if _, err := serve.Moderation.CreateCaseInquiry(ctx, moderation.CreateCaseInquiryInput{
		CaseID: caseID, AdminID: adminID, Action: "dev-seed", Kind: moderation.InquiryKindExplanation,
		Message: "請說明收款方式。", RequestID: &requestID,
	}); err != nil {
		return fmt.Errorf("寫入種子詢問：%w", err)
	}
	_, err = fmt.Fprintln(out, "已寫入商品與店家檢舉（各附一個附件）與一則詢問")
	return err
}

func seedDevReport(ctx context.Context, shared *assembly.Modules, reports *moderation.Module, account ids.AccountID, target moderation.Target, category policy.Category, description string, caseID *ids.CaseID) error {
	profile, err := shared.Buyer.Profile(ctx, account)
	if err != nil {
		return err
	}
	body, err := devSeedImage()
	if err != nil {
		return err
	}
	staged, err := shared.Media.PutSecure(ctx, media.Uploader{AccountID: account}, bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return err
	}
	requestID := uuid.NewV7()
	result, err := reports.SubmitReport(ctx, moderation.SubmitInput{
		ReporterBuyerID: profile.BuyerID, Target: target, Category: category, Description: description,
		EvidenceTokens: []string{staged.Token}, RequestID: &requestID,
	})
	if err != nil {
		return err
	}
	if caseID != nil {
		*caseID = result.Case.ID
	}
	return nil
}

func seedDevStoreLogos(ctx context.Context, shared *assembly.Modules) error {
	for _, st := range devSeedStores() {
		current, err := shared.Seller.Store(ctx, st.StoreID)
		if err != nil {
			return err
		}
		if current.LogoKey == nil || *current.LogoKey != st.LogoKey {
			continue
		}
		body, err := devSeedImage()
		if err != nil {
			return err
		}
		staged, err := shared.Media.PutPublic(ctx, media.Uploader{AccountID: st.AccountID}, bytes.NewReader(body))
		if err != nil {
			return err
		}
		if _, err := shared.Seller.UpdateProfile(ctx, seller.UpdateProfileInput{
			StoreID: st.StoreID, ExpectedVersion: current.Version, LogoToken: staged.Token, UploaderID: st.AccountID,
		}, nil); err != nil {
			return err
		}
	}
	return nil
}

func seedDevProduct(ctx context.Context, shared *assembly.Modules) (ids.ProductID, error) {
	found, err := shared.Catalog.ListSellerProducts(ctx, devSeedStoreA, catalog.SellerFilter{Query: devSeedProductTitle}, nil, 20)
	if err != nil {
		return ids.ProductID{}, err
	}
	for _, p := range found.Items {
		if p.Title == devSeedProductTitle && p.Status == catalog.StatusActive {
			return p.ID, nil
		}
	}
	owner := devSeedStores()[0].AccountID
	body, err := devSeedImage()
	if err != nil {
		return ids.ProductID{}, err
	}
	staged, err := shared.Media.PutPublic(ctx, media.Uploader{AccountID: owner}, bytes.NewReader(body))
	if err != nil {
		return ids.ProductID{}, err
	}
	product, err := shared.Catalog.CreateProduct(ctx, devSeedStoreA, media.Uploader{AccountID: owner}, catalog.ProductInput{
		Title: devSeedProductTitle, CategoryID: devSeedCategoryID,
		Skus: []catalog.SkuInput{{Currency: "TWD", Price: 100}}, Gallery: []catalog.Image{{Token: staged.Token}},
	}, nil)
	if err != nil {
		return ids.ProductID{}, err
	}
	if _, err := shared.Catalog.SetProductStatus(ctx, devSeedStoreA, product.ID, product.Version, catalog.StatusActive, nil); err != nil {
		return ids.ProductID{}, err
	}
	return product.ID, nil
}

func devSeedImage() ([]byte, error) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
