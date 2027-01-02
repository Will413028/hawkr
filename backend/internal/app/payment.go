package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/stripe"
)

func readPayment(e *config.Env, log *slog.Logger) *payment.Provider {
	switch name := e.StringOr("PAYMENT_PROVIDER", ""); name {
	case "":
		log.Warn("payment.account_provider_disabled")
		return nil
	case "fake":
		if err := requireDevEnvironment(e); err != nil {
			e.Fail("PAYMENT_PROVIDER=fake 只能在 dev 環境選到：%v", err)
			return nil
		}
		return payment.NewAutoActiveFake()
	case "stripe":
		return readStripe(e, log)
	default:
		e.Fail("PAYMENT_PROVIDER：不認得的值 %q（可用：fake、stripe）", name)
		return nil
	}
}

func readStripe(e *config.Env, log *slog.Logger) *payment.Provider {
	var collection payment.RequirementCollection
	switch v := e.StringOr("STRIPE_REQUIREMENT_COLLECTION", "provider"); v {
	case "provider":
		collection = payment.CollectionProvider
	case "platform":
		collection = payment.CollectionPlatform
	default:
		e.Fail("STRIPE_REQUIREMENT_COLLECTION：不認得的值 %q（可用：provider、platform）", v)
		return nil
	}
	key := e.StringOr("STRIPE_SECRET_KEY", "")
	if key == "" {
		log.Warn("payment.account_provider_disabled")
		return nil
	}
	whsecret := e.StringOr("STRIPE_WEBHOOK_SECRET", "")
	if whsecret == "" {
		e.Fail("STRIPE_WEBHOOK_SECRET：設了 STRIPE_SECRET_KEY 就必填")
		return nil
	}
	pubkey := e.StringOr("STRIPE_PUBLISHABLE_KEY", "")
	if pubkey == "" {
		e.Fail("STRIPE_PUBLISHABLE_KEY：設了 STRIPE_SECRET_KEY 就必填")
		return nil
	}
	namespace := e.StringOr("STRIPE_ACCOUNT_NAMESPACE", "")
	if namespace == "" {
		e.Fail("STRIPE_ACCOUNT_NAMESPACE：設了 STRIPE_SECRET_KEY 就必填")
		return nil
	}
	if err := stripe.ValidateNamespace(namespace); err != nil {
		e.Fail("STRIPE_ACCOUNT_NAMESPACE：%v", err)
		return nil
	}
	client, err := stripe.New(stripe.Config{SecretKey: key, WebhookSecret: whsecret, AccountNamespace: namespace, Logger: log})
	if err != nil {
		e.Fail("Stripe：%v", err)
		return nil
	}
	provider, err := payment.NewStripe(client, collection, pubkey)
	if err != nil {
		e.Fail("Stripe：%v", err)
		return nil
	}
	return provider
}

func readCharge(e *config.Env, log *slog.Logger) *payment.ChargeProvider {
	switch name := e.StringOr("PAYMENT_CHARGE_PROVIDER", ""); name {
	case "":
		log.Warn("payment.charge_provider_disabled")
		return nil
	case "stripe":
		cfg, ok := readChargeStripeConfig(e, log)
		if !ok {
			return nil
		}
		client, err := stripe.New(stripe.Config{SecretKey: cfg.SecretKey, WebhookSecret: cfg.WebhookSecret, AccountNamespace: cfg.Namespace, Logger: log})
		if err != nil {
			e.Fail("Stripe：%v", err)
			return nil
		}
		provider, err := payment.NewChargeStripe(client)
		if err != nil {
			e.Fail("Stripe：%v", err)
			return nil
		}
		return provider
	default:
		e.Fail("PAYMENT_CHARGE_PROVIDER：不認得的值 %q（可用：stripe）", name)
		return nil
	}
}

type chargeStripeConfig struct {
	SecretKey     string
	WebhookSecret string
	Namespace     string
}

func readChargeStripeConfig(e *config.Env, log *slog.Logger) (cfg chargeStripeConfig, ok bool) {
	cfg.SecretKey = e.StringOr("STRIPE_SECRET_KEY", "")
	if cfg.SecretKey == "" {
		log.Warn("payment.charge_provider_disabled")
		return cfg, false
	}
	cfg.WebhookSecret = e.StringOr("STRIPE_PAYMENT_WEBHOOK_SECRET", "")
	if cfg.WebhookSecret == "" {
		e.Fail("STRIPE_PAYMENT_WEBHOOK_SECRET：付款設了 STRIPE_SECRET_KEY 就必填（付款事件的 event destination 有自己的簽章密鑰）")
		return cfg, false
	}
	if cfg.WebhookSecret == e.StringOr("STRIPE_WEBHOOK_SECRET", "") {
		e.Fail("STRIPE_PAYMENT_WEBHOOK_SECRET 不能與 STRIPE_WEBHOOK_SECRET 相同：兩個 event destination 各有自己的簽章密鑰")
		return cfg, false
	}
	cfg.Namespace = e.StringOr("STRIPE_ACCOUNT_NAMESPACE", "")
	if cfg.Namespace == "" {
		e.Fail("STRIPE_ACCOUNT_NAMESPACE：付款設了 STRIPE_SECRET_KEY 就必填")
		return cfg, false
	}
	if err := stripe.ValidateNamespace(cfg.Namespace); err != nil {
		e.Fail("STRIPE_ACCOUNT_NAMESPACE：%v", err)
		return cfg, false
	}
	return cfg, true
}

func subscribeSellerPayout(bus *events.Bus, module *seller.Module) {
	events.Subscribe(bus, module.OnPayoutAccountChanged)
}

func seedPaymentAccounts(ctx context.Context, c *sellerCommand, fake *payment.Provider, storeIDs []ids.StoreID, out io.Writer) error {
	jc := jobs.NewDiscard()
	m := payment.New(payment.Deps{Preservation: assembly.NewPreservation(c.DB, time.Now), DB: c.DB, Audit: adminaudit.New(c.DB, time.Now), Events: c.Bus, Jobs: jc, Inbox: inbox.New(inbox.Deps{DB: c.DB, Jobs: jc, Now: time.Now, Logger: c.Logger}), Provider: fake, Identity: c.Identity, Now: time.Now, Logger: c.Logger})
	for _, id := range storeIDs {
		s, err := c.Seller.Store(ctx, id)
		if err != nil {
			return fmt.Errorf("讀取種子店家 %s：%w", id, err)
		}
		if err := c.DB.InTx(ctx, func(ctx context.Context) error { return m.RequestAccount(ctx, id, s.AccountID, time.Now().UTC()) }); err != nil {
			return fmt.Errorf("種子店家 %s 的收款帳戶：%w", id, err)
		}
		if err := m.EnsureAccount(ctx, id, false); err != nil {
			return fmt.Errorf("種子店家 %s 建立收款帳戶：%w", id, err)
		}
		if _, err := m.SyncAccount(ctx, id); err != nil {
			return fmt.Errorf("種子店家 %s 同步收款帳戶：%w", id, err)
		}
		acct, err := m.Account(ctx, id)
		if err != nil {
			return err
		}
		if acct.Provider != payment.FakeName {
			if _, err := fmt.Fprintf(out, "提醒：種子店家 %s 的收款帳戶屬於 %s，種子沒有改它（開通閘門照該帳戶的狀態）\n", id, acct.Provider); err != nil {
				return err
			}
			continue
		}
		if acct.Status != payment.StatusNotCreated {
			continue
		}
		if s.Status != seller.Closed {
			return fmt.Errorf("種子店家 %s 的收款帳戶沒有外部帳戶（建立沒有完成）", id)
		}
	}
	return nil
}

func (chargeStripeConfig) LogValue() slog.Value { return slog.StringValue("***") }
