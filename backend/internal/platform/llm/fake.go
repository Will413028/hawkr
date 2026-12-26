package llm

import (
	"context"
	"iter"
	"slices"
	"sync"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

const fakeName = "fake"

type fakeReply struct {
	text string
	hang bool
}

type Fake struct {
	mu       sync.Mutex
	replies  []fakeReply
	requests []*model.LLMRequest
	started  chan struct{}
}

func NewFake() *Fake { return &Fake{started: make(chan struct{}, 1)} }

func (f *Fake) Reply(texts ...string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, t := range texts {
		f.replies = append(f.replies, fakeReply{text: t})
	}
	return f
}

func (f *Fake) Hang() *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replies = append(f.replies, fakeReply{hang: true})
	return f
}

func (f *Fake) Started() <-chan struct{} { return f.started }

func (f *Fake) Requests() []*model.LLMRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}

func NewFakeModel(f *Fake) Model {
	if f == nil {
		return Model{}
	}
	return Model{llm: fakeLLM{f}, name: fakeName, provider: Gemini, status: StatusEnabled}
}

func (f *Fake) next(req *model.LLMRequest) (fakeReply, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, req)
	if len(f.replies) == 0 {
		return fakeReply{}, false
	}
	r := f.replies[0]
	if len(f.replies) > 1 {
		f.replies = f.replies[1:]
	}
	return r, true
}

type fakeLLM struct{ f *Fake }

func (fakeLLM) Name() string { return fakeName }

func (fakeLLM) Capabilities() model.Capabilities { return model.Capabilities{} }

func (l fakeLLM) GenerateContent(ctx context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	r, ok := l.f.next(req)
	return func(yield func(*model.LLMResponse, error) bool) {
		switch {
		case !ok:
		case r.hang:
			select {
			case l.f.started <- struct{}{}:
			default:
			}
			<-ctx.Done()
			yield(nil, ctx.Err())
		default:
			yield(&model.LLMResponse{Content: genai.NewContentFromText(r.text, genai.RoleModel), FinishReason: genai.FinishReasonStop}, nil)
		}
	}
}

type FakeImage struct {
	mu     sync.Mutex
	result ImageResult
	err    error
	calls  []ImageRequest
}

func NewFakeImage() *FakeImage { return &FakeImage{} }

func (f *FakeImage) Respond(result ImageResult, err error) *FakeImage {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.result, f.err = result, err
	return f
}

func (f *FakeImage) Calls() []ImageRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.calls)
}

func (f *FakeImage) GenerateImage(_ context.Context, req ImageRequest) (ImageResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, req)
	return f.result, f.err
}

func NewFakeImageModel(f *FakeImage) ImageModel {
	if f == nil {
		return ImageModel{}
	}
	return ImageModel{gen: f, name: fakeName, status: StatusEnabled}
}
