package delegation

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/gateway/internal/config"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	commonpb "github.com/Will413028/hawkr/go-pkg/proto/common"
)

type closureAuditStub struct {
	replayed      bool
	existingState string

	intents       []*accountpb.RecordAuditIntentRequest
	confirms      []*accountpb.ConfirmAuditResultRequest
	confirmCtxErr error
}

func (s *closureAuditStub) RecordAuditIntent(_ context.Context, in *accountpb.RecordAuditIntentRequest, _ int) (*accountpb.RecordAuditIntentResponse, error) {
	s.intents = append(s.intents, in)
	return &accountpb.RecordAuditIntentResponse{
		Data: &accountpb.RecordAuditIntentData{
			AuditLogId: "9001",
			Replayed:   s.replayed,
			Result:     s.existingState,
		},
	}, nil
}

func (s *closureAuditStub) ConfirmAuditResult(ctx context.Context, in *accountpb.ConfirmAuditResultRequest, _ int) (*accountpb.ConfirmAuditResultResponse, error) {
	s.confirms = append(s.confirms, in)
	s.confirmCtxErr = ctx.Err()
	return &accountpb.ConfirmAuditResultResponse{}, nil
}

func closureOrchestrator(stub *closureAuditStub) *Orchestrator {
	return &Orchestrator{Audit: stub, Cfg: config.DelegationConfig{}}
}

func closureSession() *accountpb.OperationSessionSummary {
	return &accountpb.OperationSessionSummary{SessionId: "5001"}
}

func TestOrchestrate_ReplayedPendingRowGetsClosed(t *testing.T) {
	stub := &closureAuditStub{replayed: true, existingState: "PENDING"}
	o := closureOrchestrator(stub)

	writeCalled := false
	_, denial := o.Orchestrate(context.Background(), Spec{
		Session:      closureSession(),
		Action:       "PRODUCT_UPDATE",
		ResourceType: "product",
		ResourceID:   "7001",
		ReadBefore: func(context.Context, *commonpb.DelegationContext) (*Resource, *Denial) {
			return &Resource{ID: "7001", Name: "測試商品", Version: "3", Fields: map[string]any{"name": "測試商品"}}, nil
		},
		Write: func(context.Context, *commonpb.DelegationContext) (*Resource, *Denial) {
			writeCalled = true
			return &Resource{ID: "7001", Version: "4"}, nil
		},
		SnapshotFields: []string{"name"},
	})
	if denial != nil {
		t.Fatalf("重放不該被拒絕: %+v", denial)
	}
	if writeCalled {
		t.Fatal("重放必須跳過 domain write，否則同一個變更被套用兩次")
	}
	if len(stub.confirms) != 1 {
		t.Fatalf("既有列是 PENDING，必須補一次 confirm；實際 %d 次", len(stub.confirms))
	}
	got := stub.confirms[0]
	if got.GetResult() != "SUCCEEDED" {
		t.Fatalf("重放代表寫入已成立，補記必須是 SUCCEEDED；實際 %q", got.GetResult())
	}
	if got.GetAuditLogId() != "9001" {
		t.Fatalf("補記必須指向既有那一列；實際 %q", got.GetAuditLogId())
	}
	if got.GetAfterSnapshotJson() == "" {
		t.Fatal("補記要帶 after 快照——這次讀到的就是那次寫入之後的狀態，留空等於放棄舉證素材")
	}
	if len(got.GetChangedFields()) != 0 {
		t.Fatalf("寫入前的快照已經沒了，changed_fields 只能留空；實際 %v", got.GetChangedFields())
	}
}

func TestOrchestrate_ReplayedTerminalRowStaysUntouched(t *testing.T) {
	for _, state := range []string{"SUCCEEDED", "FAILED"} {
		t.Run(state, func(t *testing.T) {
			stub := &closureAuditStub{replayed: true, existingState: state}
			o := closureOrchestrator(stub)
			_, denial := o.Orchestrate(context.Background(), Spec{
				Session:      closureSession(),
				Action:       "PRODUCT_UPDATE",
				ResourceType: "product",
				ResourceID:   "7001",
				ReadBefore: func(context.Context, *commonpb.DelegationContext) (*Resource, *Denial) {
					return &Resource{ID: "7001", Version: "3"}, nil
				},
				Write: func(context.Context, *commonpb.DelegationContext) (*Resource, *Denial) {
					t.Fatal("重放不得重跑 domain write")
					return nil, nil
				},
				SnapshotFields: []string{"name"},
			})
			if denial != nil {
				t.Fatalf("不該被拒絕: %+v", denial)
			}
			if len(stub.confirms) != 0 {
				t.Fatalf("既有列已是 %s，不得再送 confirm；實際送了 %d 次", state, len(stub.confirms))
			}
		})
	}
}

func TestOrchestrate_ConfirmSurvivesCallerCancellation(t *testing.T) {
	stub := &closureAuditStub{}
	o := closureOrchestrator(stub)

	ctx, cancel := context.WithCancel(context.Background())
	_, denial := o.Orchestrate(ctx, Spec{
		Session:      closureSession(),
		Action:       "PRODUCT_UPDATE",
		ResourceType: "product",
		ResourceID:   "7001",
		ReadBefore: func(context.Context, *commonpb.DelegationContext) (*Resource, *Denial) {
			return &Resource{ID: "7001", Version: "3", Fields: map[string]any{"name": "before"}}, nil
		},
		Write: func(context.Context, *commonpb.DelegationContext) (*Resource, *Denial) {
			cancel()
			return &Resource{ID: "7001", Version: "4", Fields: map[string]any{"name": "after"}}, nil
		},
		SnapshotFields: []string{"name"},
	})
	if denial != nil {
		t.Fatalf("不該被拒絕: %+v", denial)
	}
	if len(stub.confirms) != 1 {
		t.Fatalf("寫入已成立，confirm 必須照送；實際 %d 次", len(stub.confirms))
	}
	if stub.confirmCtxErr != nil {
		t.Fatalf("confirm 的 ctx 必須與呼叫端解耦；實際帶著 %v", stub.confirmCtxErr)
	}
}
