package reviewrelay

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/legacy/rabbitmq"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

const (
	exchangeReview = "hawkr.review"
	source         = "review-service"
)

type eventFields struct {
	EventID  string    `json:"event_id"`
	Occurred time.Time `json:"occurred"`
}

type ReviewCreatedArgs struct {
	eventFields
	ReviewID string `json:"review_id"`
}

func (ReviewCreatedArgs) Kind() string { return "legacy.review_created" }

func fields(id fmt.Stringer, at time.Time) eventFields {
	return eventFields{EventID: id.String(), Occurred: at}
}

func OnReviewCreated(q jobs.Enqueuer) func(context.Context, review.ReviewCreated) error {
	return func(ctx context.Context, e review.ReviewCreated) error {
		return q.Enqueue(ctx, ReviewCreatedArgs{fields(e.EventID, e.OccurredAt), e.ReviewID.String()}, nil)
	}
}

type Reviews interface {
	ReviewForRelay(ctx context.Context, id uuid.UUID) (review.RelayReview, error)
	ProductStats(ctx context.Context, productID uuid.UUID) (review.ProductStats, error)
	StoreStats(ctx context.Context, storeID int64) (review.StoreStats, error)
}

type Worker struct {
	Reviews Reviews
	Jobs    jobs.Enqueuer
	Log     *slog.Logger
}

func NewWorker(reviews Reviews, queue jobs.Enqueuer, log *slog.Logger) *Worker {
	return &Worker{Reviews: reviews, Jobs: queue, Log: log}
}

type typedWorker[T river.JobArgs] struct {
	river.WorkerDefaults[T]
	work func(context.Context, T) error
}

func (w *typedWorker[T]) Work(ctx context.Context, job *river.Job[T]) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	return w.work(ctx, job.Args)
}

func (w *Worker) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &typedWorker[ReviewCreatedArgs]{work: w.reviewCreated})
}

type baseEvent struct {
	EventID   string    `json:"event_id"`
	EventType string    `json:"event_type"`
	Version   string    `json:"version"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
}

func base(eventID string, at time.Time, eventType string) baseEvent {
	return baseEvent{EventID: eventID, EventType: eventType, Version: "1.0", Timestamp: at.UTC(), Source: source}
}

type reviewCreated struct {
	baseEvent
	ReviewID           int64    `json:"review_id"`
	OrderNo            string   `json:"order_no"`
	OrderItemID        int64    `json:"order_item_id"`
	StoreID            int64    `json:"store_id"`
	BuyerID            int64    `json:"buyer_id"`
	Rating             int32    `json:"rating"`
	Content            string   `json:"content,omitempty"`
	ImageKeys          []string `json:"image_keys,omitempty"`
	CreatedAt          string   `json:"created_at,omitempty"`
	AvgRating          float64  `json:"avg_rating"`
	TotalCount         int64    `json:"total_count"`
	ProductID          string   `json:"product_id"`
	ProductAvgRating   float64  `json:"product_avg_rating"`
	ProductReviewCount int64    `json:"product_review_count"`
}

func (w *Worker) enqueuePublish(ctx context.Context, eventID, exchange, key string, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return w.Jobs.Enqueue(ctx, rabbitmq.PublishArgs{EventID: eventID, Exchange: exchange, RoutingKey: key, Body: body}, rabbitmq.InsertOpts())
}

func (w *Worker) statsForCreated(ctx context.Context, storeID int64, productID uuid.UUID) (review.StoreStats, review.ProductStats, error) {
	st, err := w.Reviews.StoreStats(ctx, storeID)
	if err != nil {
		return review.StoreStats{}, review.ProductStats{}, err
	}
	pr, err := w.Reviews.ProductStats(ctx, productID)
	if err != nil {
		return review.StoreStats{}, review.ProductStats{}, err
	}
	return st, pr, nil
}

func (w *Worker) reviewCreated(ctx context.Context, a ReviewCreatedArgs) error {
	id, err := uuid.Parse(a.ReviewID)
	if err != nil {
		return fmt.Errorf("reviewrelay：評價 ID %q 不是 UUID：%w", a.ReviewID, err)
	}
	r, err := w.Reviews.ReviewForRelay(ctx, id)
	if apperr.KindOf(err) == apperr.KindNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	if !r.Public {
		return nil
	}
	st, pr, err := w.statsForCreated(ctx, r.StoreID, r.ProductID)
	if err != nil {
		return err
	}
	keys := make([]string, len(r.Images))
	for i, im := range r.Images {
		keys[i] = im.ObjectKey
	}
	return w.enqueuePublish(ctx, a.EventID, exchangeReview, "review.created", reviewCreated{
		baseEvent: base(a.EventID, a.Occurred, "REVIEW_CREATED"), OrderNo: r.OrderNo, OrderItemID: r.OrderItemID, StoreID: r.StoreID,
		BuyerID: r.BuyerID, Rating: int32(r.Rating), //nolint:gosec // rating 由 reviews_rating_check 保證 1 到 5
		Content: r.Content, ImageKeys: keys,
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339), AvgRating: st.Average, TotalCount: st.Count, ProductID: r.ProductID.String(),
		ProductAvgRating: pr.Average, ProductReviewCount: pr.Count,
	})
}
