package delegation

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"uuid"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/delegation/v1alpha1"
	moddelegation "github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type stepRecorder struct {
	log                                            []string
	beginErr, checkErr, completeErr, failTicketErr error
}

func (r *stepRecorder) note(step string) { r.log = append(r.log, step) }

func (r *stepRecorder) BeginDelegatedRead(context.Context, moddelegation.DelegatedCaller, string) (moddelegation.DelegatedReadTicket, seller.Store, error) {
	r.note("begin")
	return moddelegation.DelegatedReadTicket{}, seller.Store{StoreID: idfixture.Store(5)}, r.beginErr
}

func (r *stepRecorder) CompleteDelegatedRead(context.Context, moddelegation.DelegatedReadTicket) error {
	r.note("complete")
	return r.completeErr
}

func (r *stepRecorder) FailDelegatedRead(_ context.Context, _ moddelegation.DelegatedReadTicket, cause error) error {
	r.note("fail:" + cause.Error())
	return r.failTicketErr
}

func (r *stepRecorder) CheckDelegated(context.Context, moddelegation.DelegatedCaller) error {
	r.note("check")
	return r.checkErr
}

func (r *stepRecorder) BeginDelegatedWrite(context.Context, moddelegation.DelegatedCaller, moddelegation.DelegatedWrite) (moddelegation.DelegatedWriteTicket, seller.Store, *delegatedactor.Actor, error) {
	r.note("begin")
	return moddelegation.DelegatedWriteTicket{}, seller.Store{StoreID: idfixture.Store(5)}, &delegatedactor.Actor{StoreID: idfixture.Store(5)}, r.beginErr
}

func (r *stepRecorder) CompleteDelegatedWrite(context.Context, moddelegation.DelegatedWriteTicket) error {
	r.note("complete")
	return r.completeErr
}

func (r *stepRecorder) FailDelegatedWrite(_ context.Context, _ moddelegation.DelegatedWriteTicket, cause error) error {
	r.note("fail:" + cause.Error())
	return r.failTicketErr
}

func (r *stepRecorder) RecordDelegatedFailure(_ context.Context, _ moddelegation.DelegatedCaller, _ moddelegation.DelegatedWrite, cause error) {
	r.note("record:" + cause.Error())
}

func (r *stepRecorder) RecordDelegatedReplay(context.Context, moddelegation.DelegatedCaller, moddelegation.DelegatedWrite) error {
	r.note("replay")
	return nil
}

func wantSteps(t *testing.T, r *stepRecorder, want ...string) {
	t.Helper()
	if !slices.Equal(r.log, want) {
		t.Errorf("步驟 = %q，預期 %q", r.log, want)
	}
}

func TestReadRunsBeginActionCompleteInOrder(t *testing.T) {
	r := &stepRecorder{}
	err := Read(t.Context(), r, Caller{}, "x", func(_ context.Context, st seller.Store) error {
		if st.StoreID != idfixture.Store(5) {
			t.Errorf("store = %d", st.StoreID)
		}
		r.note("read")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantSteps(t, r, "begin", "read", "complete")
}

func TestReadSkipsTheActionWhenBeginIsRefused(t *testing.T) {
	denied := errors.New("denied")
	r := &stepRecorder{beginErr: denied}
	err := Read(t.Context(), r, Caller{}, "x", func(context.Context, seller.Store) error { r.note("read"); return nil })
	if !errors.Is(err, denied) {
		t.Fatalf("err = %v", err)
	}
	wantSteps(t, r, "begin")
}

func TestReadRecordsAnActionFailureInsteadOfCompleting(t *testing.T) {
	boom := errors.New("boom")
	r := &stepRecorder{}
	err := Read(t.Context(), r, Caller{}, "x", func(context.Context, seller.Store) error { r.note("read"); return boom })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	wantSteps(t, r, "begin", "read", "fail:boom")
}

func TestReadReturnsBothErrorsWhenTheFailureStepRefusesTheTicket(t *testing.T) {
	boom, refused := errors.New("boom"), errors.New("refused")
	r := &stepRecorder{failTicketErr: refused}
	err := Read(t.Context(), r, Caller{}, "x", func(context.Context, seller.Store) error { return boom })
	if !errors.Is(err, boom) || !errors.Is(err, refused) {
		t.Fatalf("err = %v", err)
	}
}

func TestReadReturnsACompletionFailureWithoutAFailureRecord(t *testing.T) {
	audit := errors.New("audit down")
	r := &stepRecorder{completeErr: audit}
	if err := Read(t.Context(), r, Caller{}, "x", func(context.Context, seller.Store) error { return nil }); !errors.Is(err, audit) {
		t.Fatalf("err = %v", err)
	}
	wantSteps(t, r, "begin", "complete")
}

func TestReadLetsAPanicThroughWithoutCompletingOrRecording(t *testing.T) {
	r := &stepRecorder{}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic was swallowed")
			}
		}()
		_ = Read(t.Context(), r, Caller{}, "x", func(context.Context, seller.Store) error { panic("boom") })
	}()
	wantSteps(t, r, "begin")
}

type directIdem struct{ replay *idempotency.Result }

func (i directIdem) Run(ctx context.Context, _ idempotency.Key, _ []byte, _ idempotency.ErrorCodec, do func(context.Context) ([]byte, error)) (idempotency.Result, error) {
	if i.replay != nil {
		return *i.replay, nil
	}
	out, err := do(ctx)
	return idempotency.Result{Response: out}, err
}

func write(t *testing.T, r *stepRecorder, idem directIdem, actionErr error) error {
	t.Helper()
	w := Write[*wrapperspb.StringValue]{
		Procedure: "/p", Request: &adminpb.StartDelegationRequest{RequestId: uuid.New().String()}, Audit: moddelegation.DelegatedWrite{RequestID: uuid.New()},
		New: func() *wrapperspb.StringValue { return &wrapperspb.StringValue{} },
	}
	out, err := IdempotentWrite(t.Context(), r, idem, slog.New(slog.DiscardHandler), Caller{}, w,
		func(_ context.Context, st seller.Store, actor *delegatedactor.Actor) (*wrapperspb.StringValue, error) {
			if st.StoreID != idfixture.Store(5) || actor == nil || actor.StoreID != idfixture.Store(5) {
				t.Errorf("store = %d, actor = %+v", st.StoreID, actor)
			}
			r.note("write")
			return wrapperspb.String("out"), actionErr
		})
	if err == nil && idem.replay == nil && !proto.Equal(out, wrapperspb.String("out")) {
		t.Errorf("out = %v", out)
	}
	return err
}

func TestWriteRunsCheckBeginActionCompleteInOrder(t *testing.T) {
	r := &stepRecorder{}
	if err := write(t, r, directIdem{}, nil); err != nil {
		t.Fatal(err)
	}
	wantSteps(t, r, "check", "begin", "write", "complete")
}

func TestWriteRecordsARefusedCheckWithoutBeginning(t *testing.T) {
	denied := errors.New("denied")
	r := &stepRecorder{checkErr: denied}
	if err := write(t, r, directIdem{}, nil); !errors.Is(err, denied) {
		t.Fatalf("err = %v", err)
	}
	wantSteps(t, r, "check", "record:denied")
}

func TestWriteRecordsARefusedBeginWithoutRunningTheAction(t *testing.T) {
	denied := errors.New("denied")
	r := &stepRecorder{beginErr: denied}
	if err := write(t, r, directIdem{}, nil); !errors.Is(err, denied) {
		t.Fatalf("err = %v", err)
	}
	wantSteps(t, r, "check", "begin", "record:denied")
}

func TestWriteRecordsAnActionFailureWithTheTicket(t *testing.T) {
	boom := errors.New("boom")
	r := &stepRecorder{}
	if err := write(t, r, directIdem{}, boom); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	wantSteps(t, r, "check", "begin", "write", "fail:boom")
}

func TestWriteRecordsACompletionFailureWithTheTicket(t *testing.T) {
	missing := errors.New("no audit row")
	r := &stepRecorder{completeErr: missing}
	if err := write(t, r, directIdem{}, nil); !errors.Is(err, missing) {
		t.Fatalf("err = %v", err)
	}
	wantSteps(t, r, "check", "begin", "write", "complete", "fail:no audit row")
}

func TestWriteRecordsOnlyAReplayForAStoredResponse(t *testing.T) {
	stored, err := proto.Marshal(wrapperspb.String("stored"))
	if err != nil {
		t.Fatal(err)
	}
	r := &stepRecorder{}
	if err := write(t, r, directIdem{replay: &idempotency.Result{Response: stored, Replayed: true}}, nil); err != nil {
		t.Fatal(err)
	}
	wantSteps(t, r, "check", "replay")
}
