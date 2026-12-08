package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/riverqueue/river"
)

const confirmTimeout = 10 * time.Second

type Publisher struct {
	url string
	mu  sync.Mutex
	ch  *amqp.Channel
	cn  *amqp.Connection
}

func New(url string) (*Publisher, error) {
	if url == "" {
		return nil, errors.New("rabbitmq：缺少網址")
	}
	return &Publisher{url: url}, nil
}

func (p *Publisher) channel() (*amqp.Channel, error) {
	if p.ch != nil && !p.ch.IsClosed() {
		return p.ch, nil
	}
	if p.cn == nil || p.cn.IsClosed() {
		cn, err := amqp.DialConfig(p.url, amqp.Config{Dial: amqp.DefaultDial(5 * time.Second)})
		if err != nil {
			return nil, fmt.Errorf("rabbitmq：連線：%w", err)
		}
		p.cn = cn
	}
	ch, err := p.cn.Channel()
	if err != nil {
		return nil, fmt.Errorf("rabbitmq：開 channel：%w", err)
	}
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("rabbitmq：開啟 publisher confirm：%w", err)
	}
	p.ch = ch
	return ch, nil
}

func (p *Publisher) Publish(ctx context.Context, exchange, routingKey string, body []byte) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	ch, err := p.channel()
	if err != nil {
		return err
	}
	confirm, err := ch.PublishWithDeferredConfirmWithContext(ctx, exchange, routingKey, false, false, amqp.Publishing{
		ContentType: "application/json", DeliveryMode: amqp.Persistent, Timestamp: time.Now(), Body: body,
	})
	if err != nil {
		p.ch = nil
		return fmt.Errorf("rabbitmq：送出 %s/%s：%w", exchange, routingKey, err)
	}
	cctx, cancel := context.WithTimeout(ctx, confirmTimeout)
	defer cancel()
	acked, err := confirm.WaitContext(cctx)
	if err != nil {
		p.ch = nil
		return fmt.Errorf("rabbitmq：等 broker 確認：%w", err)
	}
	if !acked {
		return fmt.Errorf("rabbitmq：broker 拒絕 %s/%s", exchange, routingKey)
	}
	return nil
}

func (p *Publisher) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cn == nil {
		return nil
	}
	return p.cn.Close()
}

type PublishArgs struct {
	EventID    string          `json:"event_id" river:"unique"`
	Exchange   string          `json:"exchange"`
	RoutingKey string          `json:"routing_key"`
	Body       json.RawMessage `json:"body"`
}

func (PublishArgs) Kind() string { return "legacy.rabbitmq_publish" }

const publishMaxAttempts = 20

func InsertOpts() *river.InsertOpts {
	return &river.InsertOpts{MaxAttempts: publishMaxAttempts, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type Sender interface {
	Publish(ctx context.Context, exchange, routingKey string, body []byte) error
}

type Worker struct {
	river.WorkerDefaults[PublishArgs]
	s Sender
}

func NewWorker(s Sender) *Worker { return &Worker{s: s} }

func (w *Worker) Work(ctx context.Context, job *river.Job[PublishArgs]) error {
	return w.Send(ctx, job.Args)
}

func (w *Worker) Send(ctx context.Context, a PublishArgs) error {
	return w.s.Publish(ctx, a.Exchange, a.RoutingKey, a.Body)
}
