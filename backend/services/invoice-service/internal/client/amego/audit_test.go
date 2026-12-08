package amego

import (
	"context"
	"testing"
)

func TestAuditFromContext_DefaultsToFirstAttempt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ctx     context.Context
		wantOp  int64
		wantSeq int
	}{
		{"沒有 audit context", context.Background(), 0, 1},
		{"呼叫端傳 0（0-based 算錯）", WithAuditContext(context.Background(), 7, 0), 7, 1},
		{"呼叫端傳負數", WithAuditContext(context.Background(), 7, -3), 7, 1},
		{"呼叫端傳合法值就原樣沿用", WithAuditContext(context.Background(), 7, 4), 7, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, seq := auditFromContext(tc.ctx)
			if op != tc.wantOp || seq != tc.wantSeq {
				t.Fatalf("operation_id/attempt_seq = %d/%d，期望 %d/%d", op, seq, tc.wantOp, tc.wantSeq)
			}
			if seq < 1 {
				t.Fatalf("attempt_seq 永遠不得小於 1（DB chk_invpaudit_attempt），實得 %d", seq)
			}
		})
	}
}
