//go:build integration

package worker

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/go-pkg/outbox"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	invoicemq "github.com/Will413028/hawkr/invoice-service/internal/mq"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres"
)

func raceCfg(lease time.Duration) outbox.Config {
	c := deadlineCfg()
	c.ClaimLease = lease
	return c
}

type countingReprocessor struct {
	mu      sync.Mutex
	calls   []int64
	entered chan struct{}
	gate    chan struct{}
	err     error
}

func (r *countingReprocessor) ReprocessFromInbox(_ context.Context, ev domain.InboxEvent) error {
	r.mu.Lock()
	r.calls = append(r.calls, ev.ID)
	n := len(r.calls)
	r.mu.Unlock()
	if r.entered != nil && n == 1 {
		close(r.entered)
	}
	if r.gate != nil {
		<-r.gate
	}
	return r.err
}

func (r *countingReprocessor) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

type barrierInboxRepo struct {
	domain.InboxRepository
	wg *sync.WaitGroup
}

func (r barrierInboxRepo) FetchDueByType(ctx context.Context, eventType string, now time.Time, limit int32) ([]domain.InboxEvent, error) {
	rows, err := r.InboxRepository.FetchDueByType(ctx, eventType, now, limit)
	r.wg.Done()
	r.wg.Wait()
	return rows, err
}

func seedDueInbox(t *testing.T, env *e2eEnv, eventID string, nextAttemptAt time.Time) int64 {
	t.Helper()
	inbox := postgres.NewInboxRepository(env.pool)
	id, inserted, err := inbox.Insert(context.Background(), domain.NewInboxEvent{
		EventID:          eventID,
		EventType:        string(pkgmq.EventTypeOrderPaid),
		RoutingKey:       "order.paid",
		Exchange:         "hawkr.order",
		BusinessDedupKey: "ORDER_PAID:" + env.orderNo,
		AggregateRef:     &env.orderNo,
		Payload:          e2ePaidBody(t, eventID, env),
		Status:           "RECEIVED",
		NextAttemptAt:    nextAttemptAt,
		OccurredAt:       time.Now().UTC(),
		Now:              time.Now().UTC(),
	})
	if err != nil || !inserted {
		t.Fatalf("seed inbox: id=%d inserted=%v err=%v", id, inserted, err)
	}
	return id
}

func containsDLRow(evs []domain.InboxEvent, id int64) bool {
	for _, e := range evs {
		if e.ID == id {
			return true
		}
	}
	return false
}

func inboxRowState(t *testing.T, env *e2eEnv, id int64) (status string, attempt int32, nextAt time.Time) {
	t.Helper()
	if err := env.pool.QueryRow(context.Background(),
		`SELECT status, attempt_count, next_attempt_at FROM invoice_inbox_events WHERE id=$1`,
		id).Scan(&status, &attempt, &nextAt); err != nil {
		t.Fatalf("read inbox row %d: %v", id, err)
	}
	return
}

func TestIntegration_DLRace_ClaimIsAtomicUnderRealConcurrency(t *testing.T) {
	ctx := context.Background()
	env := setupE2E(t)
	repo := postgres.NewInboxRepository(env.pool)

	now := time.Now().UTC()
	id := seedDueInbox(t, env, "evt-atomic", now.Add(-time.Minute))

	const racers = 16
	var wins atomic.Int64
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			ok, err := repo.Claim(ctx, id, now.Add(dlClaimLease), now)
			if err != nil {
				t.Errorf("claim: %v", err)
				return
			}
			if ok {
				wins.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if got := wins.Load(); got != 1 {
		t.Fatalf("%d 個併發 claim 有 %d 個成功，want 1 —— CAS 不原子，"+
			"同一列會被多個副本同時處理", racers, got)
	}
}

func TestIntegration_DLRace_TwoPodsProduceOneInvoice(t *testing.T) {
	ctx := context.Background()
	env := setupE2E(t)
	repo := postgres.NewInboxRepository(env.pool)

	id := seedDueInbox(t, env, "evt-twopods", time.Now().UTC().Add(-time.Minute))

	rp := &countingReprocessor{}
	var barrier sync.WaitGroup
	barrier.Add(2)
	braked := barrierInboxRepo{InboxRepository: repo, wg: &barrier}
	podA := NewDeadlineWorker(braked, rp, strictRefundReprocessor{}, deadlineCfg(), dlParkInterval, nil, testObsC, nil)
	podB := NewDeadlineWorker(braked, rp, strictRefundReprocessor{}, deadlineCfg(), dlParkInterval, nil, testObsC, nil)

	var wg sync.WaitGroup
	for _, w := range []*DeadlineWorker{podA, podB} {
		wg.Add(1)
		go func(w *DeadlineWorker) {
			defer wg.Done()
			if err := w.RunOnce(ctx); err != nil {
				t.Errorf("RunOnce: %v", err)
			}
		}(w)
	}
	wg.Wait()

	if got := rp.count(); got != 1 {
		t.Fatalf("兩個 pod 同時掃描，副作用跑了 %d 次，want 1 —— 同一張訂單被開了 %d 次票", got, got)
	}
	if n := countRows(t, env, `SELECT count(*) FROM invoice_documents WHERE source_ref=$1`, env.orderNo); n != 0 {
		t.Fatalf("countingReprocessor 不該產生 document，卻有 %d 列（測試自身失準）", n)
	}
	if status, _, _ := inboxRowState(t, env, id); status != "PROCESSED" {
		t.Fatalf("成功處理後 inbox 狀態 = %s，want PROCESSED", status)
	}
}

func TestIntegration_DLRace_TwoPodsRealIssuanceOneDocument(t *testing.T) {
	ctx := context.Background()
	env := setupE2E(t)
	repo := postgres.NewInboxRepository(env.pool)

	seedDueInbox(t, env, "evt-realissue", time.Now().UTC().Add(-time.Minute))

	var barrier sync.WaitGroup
	barrier.Add(2)
	braked := barrierInboxRepo{InboxRepository: repo, wg: &barrier}
	podA := NewDeadlineWorker(braked, env.paid, strictRefundReprocessor{}, deadlineCfg(), dlParkInterval, nil, testObsC, nil)
	podB := NewDeadlineWorker(braked, env.paid, strictRefundReprocessor{}, deadlineCfg(), dlParkInterval, nil, testObsC, nil)

	var wg sync.WaitGroup
	for _, w := range []*DeadlineWorker{podA, podB} {
		wg.Add(1)
		go func(w *DeadlineWorker) {
			defer wg.Done()
			if err := w.RunOnce(ctx); err != nil {
				t.Errorf("RunOnce: %v", err)
			}
		}(w)
	}
	wg.Wait()

	if n := countRows(t, env, `SELECT count(*) FROM invoice_documents WHERE source_ref=$1`, env.orderNo); n != 1 {
		t.Fatalf("invoice_documents = %d 列，want 1 —— 一張訂單開出多張發票", n)
	}
	if n := countRows(t, env,
		`SELECT count(*) FROM invoice_operations o JOIN invoice_documents d ON d.id=o.document_id
		  WHERE d.source_ref=$1`, env.orderNo); n != 1 {
		t.Fatalf("invoice_operations = %d 列，want 1 —— INV.op 會送出多次 AMEGO 開票", n)
	}
	if got := env.orderFax.calls.Load(); got != 1 {
		t.Fatalf("ORD GetOrderInvoiceSnapshot 被呼叫 %d 次，want 1", got)
	}
}

func TestIntegration_DLRace_ExpiredLeaseLetsASecondPodInWhileTheFirstStillRuns(t *testing.T) {
	ctx := context.Background()
	env := setupE2E(t)
	repo := postgres.NewInboxRepository(env.pool)

	id := seedDueInbox(t, env, "evt-expired", time.Now().UTC().Add(-time.Minute))

	const lease = 80 * time.Millisecond
	rpA := &countingReprocessor{entered: make(chan struct{}), gate: make(chan struct{})}
	rpB := &countingReprocessor{}
	podA := NewDeadlineWorker(repo, rpA, strictRefundReprocessor{}, raceCfg(lease), dlParkInterval, nil, testObsC, nil)
	podB := NewDeadlineWorker(repo, rpB, strictRefundReprocessor{}, raceCfg(dlClaimLease), dlParkInterval, nil, testObsC, nil)

	doneA := make(chan struct{})
	go func() {
		defer close(doneA)
		if err := podA.RunOnce(ctx); err != nil {
			t.Errorf("pod A RunOnce: %v", err)
		}
	}()

	select {
	case <-rpA.entered:
	case <-time.After(30 * time.Second):
		t.Fatal("pod A 從未進入副作用 —— 種子沒有進入 INV.dl 的候選集合，本支的前提不成立")
	}
	time.Sleep(lease + 40*time.Millisecond)

	if err := podB.RunOnce(ctx); err != nil {
		t.Fatalf("pod B RunOnce: %v", err)
	}

	gotB := rpB.count()
	close(rpA.gate)
	<-doneA

	if gotB != 1 {
		t.Fatalf("租約（%v）已到期而 pod B 沒有搶到（副作用 %d 次）—— "+
			"本支的前提沒有成立，後面的斷言沒有意義", lease, gotB)
	}

	total := rpA.count() + gotB
	if total != 2 {
		t.Fatalf("副作用總次數 = %d，want 2（A 一次、B 一次）", total)
	}
	status, _, _ := inboxRowState(t, env, id)
	t.Logf("租約 %v < 單筆耗時 ⇒ 同一列跑了 %d 次副作用；殭屍持有者 A 的 MarkDone "+
		"仍然落地（列狀態=%s，rows=0 被當成成功）", lease, total, status)
}

func TestIntegration_DLRace_ZombieHolderCanResetALiveHoldersLease(t *testing.T) {
	ctx := context.Background()
	env := setupE2E(t)
	repo := postgres.NewInboxRepository(env.pool)

	now := time.Now().UTC()
	id := seedDueInbox(t, env, "evt-zombie", now.Add(-time.Minute))

	if ok, err := repo.Claim(ctx, id, now.Add(-time.Second), now); err != nil || !ok {
		t.Fatalf("A claim: ok=%v err=%v", ok, err)
	}
	if ok, err := repo.Claim(ctx, id, now.Add(dlClaimLease), now); err != nil || !ok {
		t.Fatalf("B claim 應成功（A 租約已到期）：ok=%v err=%v", ok, err)
	}
	if _, _, nextAt := inboxRowState(t, env, id); !nextAt.After(now.Add(dlClaimLease - time.Minute)) {
		t.Fatalf("B 的租約沒有寫進去（next_attempt_at=%v）", nextAt)
	}

	ok, err := repo.UpdateAttempt(ctx, id, 1, now.Add(2*time.Second), nil)
	if err != nil {
		t.Fatalf("zombie UpdateAttempt: %v", err)
	}
	if !ok {
		t.Skip("UpdateAttempt 已帶租約 fence（rows=0）—— 本攻擊不成立，這是好事")
	}

	due, err := repo.FetchDueByType(ctx, string(pkgmq.EventTypeOrderPaid), now.Add(3*time.Second), 10)
	if err != nil {
		t.Fatalf("FetchDueByType: %v", err)
	}
	found := false
	for _, e := range due {
		if e.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("殭屍寫入之後該列沒有回到候選集合 —— 攻擊不成立")
	}
	t.Logf("殭屍持有者（租約已到期）的 UpdateAttempt 覆蓋了現任持有者 B 的租約：" +
		"該列在 B 仍在工作時回到候選集合，第三個副本可再搶一次。" +
		"⇒ MarkDone/MarkFailed/UpdateAttempt 都沒有 fencing token，" +
		"唯一的保證是「租約 > 單筆最壞耗時」這個數字關係。")
}

func TestIntegration_DLRace_ZombieCannotResurrectACompletedRow(t *testing.T) {
	ctx := context.Background()
	env := setupE2E(t)
	repo := postgres.NewInboxRepository(env.pool)

	now := time.Now().UTC()
	id := seedDueInbox(t, env, "evt-resurrect", now.Add(-time.Minute))

	if ok, err := repo.Claim(ctx, id, now.Add(-time.Second), now); err != nil || !ok {
		t.Fatalf("A claim: ok=%v err=%v", ok, err)
	}
	if ok, err := repo.Claim(ctx, id, now.Add(dlClaimLease), now); err != nil || !ok {
		t.Fatalf("B claim: ok=%v err=%v", ok, err)
	}
	if ok, err := repo.MarkProcessed(ctx, id, now); err != nil || !ok {
		t.Fatalf("B MarkProcessed: ok=%v err=%v", ok, err)
	}

	for _, tc := range []struct {
		name string
		run  func() (bool, error)
	}{
		{"UpdateAttempt", func() (bool, error) { return repo.UpdateAttempt(ctx, id, 1, now.Add(time.Second), nil) }},
		{"MarkFailed", func() (bool, error) { return repo.MarkFailed(ctx, id, "zombie", now.Add(time.Second)) }},
		{"MarkDeferred", func() (bool, error) { return repo.MarkDeferred(ctx, id, now.Add(time.Second)) }},
	} {
		ok, err := tc.run()
		if err != nil {
			t.Fatalf("zombie %s: %v", tc.name, err)
		}
		if ok {
			t.Fatalf("殭屍持有者的 %s 打在一列已 PROCESSED 的事件上並生效 —— "+
				"一張已經開好的發票會被重開", tc.name)
		}
	}
	if status, _, _ := inboxRowState(t, env, id); status != "PROCESSED" {
		t.Fatalf("狀態被殭屍改成 %s，want PROCESSED", status)
	}
}

func TestIntegration_DLRace_CrashMidSideEffectIsRecoveredAndIdempotent(t *testing.T) {
	ctx := context.Background()
	env := setupE2E(t)
	repo := postgres.NewInboxRepository(env.pool)

	now := time.Now().UTC()
	id := seedDueInbox(t, env, "evt-crash", now.Add(-time.Minute))

	const crashLease = 150 * time.Millisecond
	if ok, err := repo.Claim(ctx, id, now.Add(crashLease), now); err != nil || !ok {
		t.Fatalf("A claim: ok=%v err=%v", ok, err)
	}
	ev, err := repo.FetchDueByType(ctx, string(pkgmq.EventTypeOrderPaid), now, 10)
	if err != nil {
		t.Fatalf("FetchDueByType: %v", err)
	}
	if containsDLRow(ev, id) {
		t.Fatal("claim 之後該列仍在候選集合裡 —— 這不是搶佔")
	}

	if err := env.paid.ReprocessFromInbox(ctx, domain.InboxEvent{
		ID: id, EventType: string(pkgmq.EventTypeOrderPaid),
		AggregateRef: &env.orderNo, Payload: e2ePaidBody(t, "evt-crash", env),
		Status: "RECEIVED", OccurredAt: now,
	}); err != nil {
		t.Fatalf("A 的副作用: %v", err)
	}
	if n := countRows(t, env, `SELECT count(*) FROM invoice_documents WHERE source_ref=$1`, env.orderNo); n != 1 {
		t.Fatalf("第一次副作用後 document = %d 列，want 1", n)
	}
	if status, _, _ := inboxRowState(t, env, id); status != "RECEIVED" {
		t.Fatalf("模擬崩潰後狀態 = %s，want RECEIVED（沒有人標記過它）", status)
	}

	time.Sleep(crashLease + 100*time.Millisecond)
	back, err := repo.FetchDueByType(ctx, string(pkgmq.EventTypeOrderPaid), time.Now().UTC(), 10)
	if err != nil {
		t.Fatalf("FetchDueByType: %v", err)
	}
	if !containsDLRow(back, id) {
		t.Fatal("租約到期後該列沒有回到候選集合 —— claim 是永久旗標，" +
			"持有者崩潰即該訂單永遠開不出發票")
	}

	podB := NewDeadlineWorker(repo, env.paid, strictRefundReprocessor{}, deadlineCfg(), dlParkInterval, nil, testObsC, nil)
	if err := podB.RunOnce(ctx); err != nil {
		t.Fatalf("pod B RunOnce: %v", err)
	}
	if n := countRows(t, env, `SELECT count(*) FROM invoice_documents WHERE source_ref=$1`, env.orderNo); n != 1 {
		t.Fatalf("崩潰後重跑產生了 %d 張 document，want 1 —— 一張訂單開出兩張發票", n)
	}
	if n := countRows(t, env,
		`SELECT count(*) FROM invoice_operations o JOIN invoice_documents d ON d.id=o.document_id
		  WHERE d.source_ref=$1`, env.orderNo); n != 1 {
		t.Fatalf("崩潰後重跑產生了 %d 個 operation，want 1 —— AMEGO 會被送兩次開票", n)
	}
	if status, _, _ := inboxRowState(t, env, id); status != "PROCESSED" {
		t.Fatalf("接手成功後狀態 = %s，want PROCESSED", status)
	}
}

func TestIntegration_DLRace_RunningHandlerIsNotPreemptedByARealScan(t *testing.T) {
	ctx := context.Background()
	env := setupE2E(t)
	repo := postgres.NewInboxRepository(env.pool)

	failing := invoicemq.NewOrderPaidConsumer(repo, env.uc,
		invoicemq.UnavailableOrderFactsClient{}, invoicemq.UnavailablePaymentFactsClient{},
		invoicemq.UnimplementedAdjustmentApplier{}, nil, nil)
	if err := failing.Handle(ctx, "order.paid", e2ePaidBody(t, "evt-handlerlease", env)); err == nil {
		t.Fatal("peer client 不可用時 handler 必須 fail-loud")
	}

	var id int64
	var nextAt time.Time
	if err := env.pool.QueryRow(ctx,
		`SELECT id, next_attempt_at FROM invoice_inbox_events WHERE business_dedup_key=$1`,
		"ORDER_PAID:"+env.orderNo).Scan(&id, &nextAt); err != nil {
		t.Fatalf("read inbox row: %v", err)
	}

	rp := &countingReprocessor{}
	dl := NewDeadlineWorker(repo, rp, strictRefundReprocessor{}, deadlineCfg(), dlParkInterval, nil, testObsC, nil)
	if err := dl.RunOnce(ctx); err != nil {
		t.Fatalf("INV.dl RunOnce: %v", err)
	}
	if got := rp.count(); got != 0 {
		t.Fatalf("handler 剛落庫的那一列就被兜底掃描搶走（副作用 %d 次）—— "+
			"handlerLease 沒有生效，兩條路徑會同時跑 §7.1.2 步驟 5–9", got)
	}
	if reserved := time.Until(nextAt); reserved <= 0 {
		t.Fatalf("落庫時預留的租約已經是過去（next_attempt_at=%v）", nextAt)
	}

	due, err := repo.FetchDueByType(ctx, string(pkgmq.EventTypeOrderPaid), nextAt.Add(time.Second), 10)
	if err != nil {
		t.Fatalf("FetchDueByType: %v", err)
	}
	found := false
	for _, e := range due {
		if e.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("handlerLease 到期後該列仍不在候選集合 —— 失敗的 order.paid 永遠沒有人接手")
	}
}

func TestIntegration_DLRace_ConsumerCanStealTheRowFromAClaimedWorker(t *testing.T) {
	ctx := context.Background()
	env := setupE2E(t)
	repo := postgres.NewInboxRepository(env.pool)

	now := time.Now().UTC()
	id := seedDueInbox(t, env, "evt-steal", now.Add(-time.Minute))

	if ok, err := repo.Claim(ctx, id, now.Add(dlClaimLease), now); err != nil || !ok {
		t.Fatalf("worker claim: ok=%v err=%v", ok, err)
	}

	ok, err := repo.MarkProcessed(ctx, id, now)
	if err != nil {
		t.Fatalf("consumer MarkProcessed: %v", err)
	}
	if !ok {
		t.Skip("MarkProcessed 已帶租約 fence（rows=0）—— 本不對稱不存在，這是好事")
	}
	t.Log("consumer 的 MarkProcessed 沒有租約述詞：它可以把一列**已被 worker claim**的事件" +
		"標成 PROCESSED，而 worker 正在跑第二份副作用。" +
		"擋住這件事的唯一機制是 handlerLease(60s) > handler 最壞耗時，不是任何 CAS。")
}

type strictRefundReprocessor struct{}

func (strictRefundReprocessor) ReprocessFromInbox(_ context.Context, ev domain.InboxEvent) error {
	return fmt.Errorf("非退款事件卻走了退款重跑入口（inbox_id=%d, event_type=%s）—— 分派寫反了",
		ev.ID, ev.EventType)
}
