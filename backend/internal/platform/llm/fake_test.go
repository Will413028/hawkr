package llm

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/adk/v2/model"
)

func collect(t *testing.T, m Model, ctx context.Context) (texts []string, errs []error) {
	t.Helper()
	for r, err := range m.LLM().GenerateContent(ctx, &model.LLMRequest{}, false) {
		if err != nil {
			errs = append(errs, err)
			continue
		}
		texts = append(texts, r.Content.Parts[0].Text)
	}
	return texts, errs
}

func TestFakeModelPlaysItsRepliesInOrderAndRecordsTheRequests(t *testing.T) {
	f := NewFake().Reply("一", "二")
	m := NewFakeModel(f)
	for _, want := range []string{"一", "二", "二"} {
		if got, errs := collect(t, m, context.Background()); len(errs) != 0 || len(got) != 1 || got[0] != want {
			t.Fatalf("got = %v %v，要 %s", got, errs, want)
		}
	}
	if n := len(f.Requests()); n != 3 || !m.Enabled() {
		t.Fatalf("requests = %d enabled = %v", n, m.Enabled())
	}
}

func TestFakeModelHangsUntilItsContextEnds(t *testing.T) {
	f := NewFake().Hang()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan []error, 1)
	go func() {
		_, errs := collect(t, NewFakeModel(f), ctx)
		done <- errs
	}()
	<-f.Started()
	cancel()
	if errs := <-done; len(errs) != 1 || !errors.Is(errs[0], context.Canceled) {
		t.Fatalf("errs = %v", errs)
	}
}

func TestNilFakesAreNotConfiguredProviders(t *testing.T) {
	if m := NewFakeModel(nil); m.LLM() != nil || m.Enabled() {
		t.Errorf("model = %+v", m)
	}
	if m := NewFakeImageModel(nil); m.Configured() || m.Enabled() {
		t.Errorf("image model = %+v", m)
	}
}
