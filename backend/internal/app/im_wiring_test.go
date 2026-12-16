package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"testing"
	"time"
)

type workerRunnerProbe struct {
	run func(context.Context)
}

func (p workerRunnerProbe) Run(ctx context.Context, _ string, _ *slog.Logger) { p.run(ctx) }

func TestServeRunnerRegistryRunsIMAndNotification(t *testing.T) {
	called := make(chan string, 2)
	runners := newServeRunners(
		func(ctx context.Context) error { <-ctx.Done(); called <- "im"; return ctx.Err() },
		func(ctx context.Context) error { <-ctx.Done(); called <- "notification"; return ctx.Err() },
	)
	if got := []string{runners[0].name, runners[1].name}; !slices.Equal(got, []string{"im", "notification"}) {
		t.Fatalf("serve runner names = %v", got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- runServeRunners(ctx, runners) }()
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("runner shutdown: %v", err)
	}
	got := []string{<-called, <-called}
	slices.Sort(got)
	if !slices.Equal(got, []string{"im", "notification"}) {
		t.Fatalf("runners called = %v", got)
	}
}

func TestWorkerConsumerRegistryRunsBuyerCRMAndCouponConsumers(t *testing.T) {
	called := map[string]bool{}
	consumers := newWorkerConsumers(
		workerRunnerProbe{run: func(context.Context) { called["buyer"] = true }},
		workerRunnerProbe{run: func(context.Context) { called["crm"] = true }},
		workerRunnerProbe{run: func(context.Context) { called["coupon"] = true }},
		workerRunnerProbe{run: func(context.Context) { called["catalog"] = true }},
		"rabbitmq://test", nil,
	)
	for _, consumer := range consumers {
		consumer.run(t.Context())
	}
	if got := []string{consumers[0].name, consumers[1].name, consumers[2].name, consumers[3].name}; !slices.Equal(got, []string{"buyer", "crm", "coupon", "catalog"}) {
		t.Fatalf("worker consumer names = %v", got)
	}
	if len(called) != 4 {
		t.Fatalf("consumers called = %v", called)
	}
}

func TestJoinRunsCancelsTheRestWhenOneFails(t *testing.T) {
	boom := errors.New("listen 失敗")
	stopped := make(chan struct{})
	waiting := func(ctx context.Context) error { <-ctx.Done(); close(stopped); return ctx.Err() }
	err := joinRuns(waiting, func(context.Context) error { return boom })(t.Context())
	if !errors.Is(err, boom) {
		t.Fatalf("失敗要回傳：%v", err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("另一個元件沒有被取消")
	}
}

func TestJoinRunsReturnsNilWhenCtxEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	waitingA := func(ctx context.Context) error { <-ctx.Done(); return nil }
	waitingB := func(ctx context.Context) error { <-ctx.Done(); return nil }
	done := make(chan error, 1)
	go func() { done <- joinRuns(waitingA, waitingB)(ctx) }()
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("ctx 結束應回 nil：%v", err)
	}
}

func listenOnce(t *testing.T) listening {
	t.Helper()
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return listening{ln, newServer(http.NewServeMux())}
}

func TestServeWithRunStopsTheServersAndFailsWhenRunFails(t *testing.T) {
	boom := errors.New("listen 連線失敗")
	err := serveWithRun(t.Context(), func(context.Context) error { return boom }, listenOnce(t))
	if !errors.Is(err, boom) {
		t.Fatalf("Run 的錯誤要讓 serve 失敗：%v", err)
	}
}

func TestServeWithRunTreatsAnEarlyNilReturnAsFailure(t *testing.T) {
	if err := serveWithRun(t.Context(), func(context.Context) error { return nil }, listenOnce(t)); err == nil {
		t.Fatal("Run 在 ctx 結束前返回要算失敗")
	}
}

func TestServeWithRunEndsRunWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	started := make(chan struct{})
	ended := make(chan struct{})
	run := func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		close(ended)
		return ctx.Err()
	}
	done := make(chan error, 1)
	go func() { done <- serveWithRun(ctx, run, listenOnce(t)) }()
	<-started
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("ctx 取消的正常結束不該有錯誤：%v", err)
	}
	<-ended
}

type failingListener struct {
	net.Listener
	fail chan struct{}
}

func (l failingListener) Accept() (net.Conn, error) {
	<-l.fail
	return nil, errors.New("accept 失敗")
}

func TestServeWithRunCancelsRunBeforeShutdownWhenAServerFails(t *testing.T) {
	base := listenOnce(t)
	failing := listening{failingListener{base.ln, make(chan struct{})}, base.srv}
	fail := failing.ln.(failingListener).fail

	var runCtx context.Context
	started := make(chan struct{})
	run := func(ctx context.Context) error {
		runCtx = ctx
		close(started)
		<-ctx.Done()
		return ctx.Err()
	}

	inFlight := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(http.ResponseWriter, *http.Request) {
		close(inFlight)
		select {
		case <-runCtx.Done():
		case <-t.Context().Done():
		}
	})
	healthy := listenOnce(t)
	healthy.srv.Handler = mux

	done := make(chan error, 1)
	go func() { done <- serveWithRun(t.Context(), run, failing, healthy) }()
	<-started
	go func() {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+healthy.ln.Addr().String()+"/", nil)
		if err != nil {
			return
		}
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
		}
	}()
	select {
	case <-inFlight:
	case <-time.After(5 * time.Second):
		t.Fatal("進行中的請求沒有抵達 handler")
	}
	close(fail)
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("server 失敗要讓 serve 回錯誤")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("serve 沒有在安全上限內返回")
	}
}
