package rating

import "testing"

func TestAQueueLeaseOutlivesTheLongestRun(t *testing.T) {
	t.Parallel()
	limit := (&runWorker{}).Timeout(nil)
	if queueConfig.MaxRun != limit || queueConfig.Lease <= limit {
		t.Fatalf("租約 %v 要長於單次執行上限 %v（佇列設定的上限 %v）", queueConfig.Lease, limit, queueConfig.MaxRun)
	}
}
