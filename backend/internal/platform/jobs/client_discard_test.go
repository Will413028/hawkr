package jobs

import "testing"

func TestNewDiscardAcceptsAndDropsJobs(t *testing.T) {
	t.Parallel()
	if err := NewDiscard().Enqueue(t.Context(), nil, nil); err != nil {
		t.Fatalf("不排工作的 client：Enqueue = %v，預期 nil", err)
	}
}
