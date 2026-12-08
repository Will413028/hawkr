package client

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/client/buyer"
	"github.com/Will413028/hawkr/invoice-service/internal/client/media"
	"github.com/Will413028/hawkr/invoice-service/internal/client/order"
	"github.com/Will413028/hawkr/invoice-service/internal/client/payment"
	"github.com/Will413028/hawkr/invoice-service/internal/client/seller"
	"github.com/Will413028/hawkr/invoice-service/internal/config"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	invoicegrpc "github.com/Will413028/hawkr/invoice-service/internal/grpc"
	invoicemq "github.com/Will413028/hawkr/invoice-service/internal/mq"
	"github.com/Will413028/hawkr/invoice-service/internal/usecase"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

var Module = fx.Module("client",
	fx.Provide(newAmegoClient),
	fx.Provide(newSellerClient),
	fx.Provide(fx.Annotate(newSellerClient, fx.As(new(invoicegrpc.SellerNameResolver)))),
	fx.Provide(newMediaClient),
	fx.Provide(fx.Annotate(newMediaClient, fx.As(new(usecase.SecureAssetReader)))),
	fx.Provide(fx.Annotate(newMediaClient, fx.As(new(usecase.TaxEvidenceReader)))),
	fx.Provide(fx.Annotate(newMediaClient, fx.As(new(invoicegrpc.EvidenceMetadataResolver)))),
	fx.Provide(fx.Annotate(newMediaClient, fx.As(new(usecase.UnlockEvidenceFinalizer)))),
	fx.Provide(fx.Annotate(newOrderClient, fx.As(new(invoicemq.OrderFactsClient)))),
	fx.Provide(fx.Annotate(newOrderClient, fx.As(new(usecase.OrderSnapshotReviser)))),
	fx.Provide(fx.Annotate(newPaymentClient, fx.As(new(invoicemq.PaymentFactsClient)))),
	fx.Provide(fx.Annotate(newBuyerClient, fx.As(new(invoicegrpc.BuyerNameResolver)))),
)

func newOrderClient(lc fx.Lifecycle, cfg *config.Config, prefs domain.BuyerPreferenceRepository) (*order.Client, error) {
	return order.NewClient(lc, cfg.Peers.OrderAddr, order.RepoPreferenceReader{Repo: prefs})
}

func newPaymentClient(lc fx.Lifecycle, cfg *config.Config) (*payment.Client, error) {
	return payment.NewClient(lc, cfg.Peers.PaymentAddr)
}

func newBuyerClient(lc fx.Lifecycle, cfg *config.Config) (*buyer.Client, error) {
	return buyer.NewClient(lc, cfg.Peers.BuyerAddr)
}

func newSellerClient(lc fx.Lifecycle, cfg *config.Config) (*seller.Client, error) {
	return seller.NewClient(lc, cfg.Peers.SellerAddr)
}

func newMediaClient(lc fx.Lifecycle, cfg *config.Config) (*media.Client, error) {
	return media.NewClient(lc, cfg.Peers.MediaAddr)
}

func newAmegoClient(cfg *config.Config, audits domain.AuditRepository, log *zap.Logger) (amego.Client, error) {
	deadlines := amego.Deadlines{
		Issue: time.Duration(cfg.Amego.TimeoutIssueMS) * time.Millisecond,
		Query: time.Duration(cfg.Amego.TimeoutQueryMS) * time.Millisecond,
		List:  20 * time.Second,
		Time:  5 * time.Second,
	}
	transport, err := amego.NewTransport(context.Background(), cfg.Amego.BaseURL, cfg.Amego.ProxyCallerKeyFile, deadlines.Issue+5*time.Second)
	if err != nil {
		return nil, err
	}
	return amego.New(amego.Options{
		BaseURL:          cfg.Amego.BaseURL,
		HTTPClient:       transport,
		Audit:            &repoAuditSink{repo: audits, log: log},
		AllowRealInvoice: cfg.Amego.AllowRealInvoice,
		TestInvoice:      cfg.Amego.TestInvoice,
		RateLimitQPS:     cfg.Amego.RateLimitQPS,
		Breaker: amego.BreakerSettings{
			MaxRequests: uint32(cfg.Amego.CBMaxRequests), //nolint:gosec // 值域由 Config.Validate 守
			Interval:    30 * time.Second,
			Timeout:     time.Duration(cfg.Amego.CBTimeoutSeconds) * time.Second,
			Failures:    uint32(cfg.Amego.CBFailureThreshold), //nolint:gosec // 同上
		},
		Deadlines: deadlines,
	})
}
