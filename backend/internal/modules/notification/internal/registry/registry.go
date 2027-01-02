package registry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Content struct {
	Title uitext.Message
	Body  uitext.Message

	Fragments []uitext.Message
}

func (c Content) locale() (uitext.Locale, error) {
	l := c.Title.Lang()
	for _, m := range append([]uitext.Message{c.Body}, c.Fragments...) {
		if m.Lang() != l {
			return "", fmt.Errorf("文字各部分的語系不一致：%q 與 %q", l, m.Lang())
		}
	}
	if l == "" {
		return "", fmt.Errorf("文字沒有標明語系")
	}
	return l, nil
}

type Definition[P any] struct {
	Name string

	Audiences []model.Audience

	Fanout bool

	FixedLocale uitext.Locale

	Category model.PrefCategory

	Presentation model.Presentation

	StateHint model.StateHint

	Channels []model.Channel

	IdempotencySource string

	IdempotencyKey func(P) string

	OccurredAt func(P) time.Time

	Recipient func(P) Recipient

	Expand func(ctx context.Context, r Resolver, p P) (*Expansion, error)

	StillValid func(ctx context.Context, v Validity, p P) (bool, error)

	NotAfter func(p P) (time.Time, bool)

	Broadcast *Broadcast[P]

	Spawned bool

	Aggregatable   bool
	AggregationKey func(P) string

	Actors func(P) []ids.AccountID

	Text func(l uitext.Locale, p P) (Content, error)

	Load       func(ctx context.Context, src Sources, ps []P) ([]Loaded, error)
	TextLoaded func(l uitext.Locale, p P, ld Loaded) (Content, error)

	ExampleLoaded Loaded

	DeepLink func(P) string

	DeepLinkLoaded func(p P, ld Loaded) string

	ImageKey func(P) string

	Example P
}

type AnnouncementText struct{ Title, Body string }

type Sources interface {
	Announcements(ctx context.Context, ids []ids.AnnouncementID) (map[ids.AnnouncementID]AnnouncementText, error)

	StoreCodes(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]int64, error)
}

type Validity interface {
	VoucherAvailable(ctx context.Context, buyerID ids.BuyerID, voucherID ids.VoucherID) (bool, error)
}

type Loaded struct {
	Announcement *AnnouncementText

	StoreCode int64
}

type Recipient struct {
	AccountID ids.AccountID
	StoreID   ids.StoreID
}

type Resolved struct {
	Recipient      Recipient
	AggregationKey string
	ActorAccounts  []ids.AccountID
}

type Spec struct {
	Name              string
	Audiences         []model.Audience
	Fanout            bool
	Category          model.PrefCategory
	Presentation      model.Presentation
	StateHint         model.StateHint
	Channels          []model.Channel
	IdempotencySource string
	Aggregatable      bool

	Broadcast bool
	Child     string
	Spawned   bool

	Revalidates bool
}

func (s Spec) Audience() model.Audience { return s.Audiences[0] }

func (s Spec) Reaches(a model.Audience) bool { return slices.Contains(s.Audiences, a) }

type Rendered struct {
	Title          string
	Body           string
	DeepLink       string
	ImageKey       string
	Presentation   model.Presentation
	StateHint      model.StateHint
	AggregationKey string
	ActorAccounts  []ids.AccountID

	Locale uitext.Locale
}

type Entry interface {
	Spec() Spec

	IdempotencyKey(params json.RawMessage) (string, error)

	OccurredAt(params json.RawMessage) (time.Time, error)

	Render(l uitext.Locale, params json.RawMessage) (Rendered, error)

	Load(ctx context.Context, src Sources, params []json.RawMessage) (loaded []Loaded, rowErrs []error, err error)

	RenderLoaded(l uitext.Locale, params json.RawMessage, ld Loaded) (Rendered, error)

	Resolve(params json.RawMessage) (Resolved, error)

	Expand(ctx context.Context, r Resolver, params json.RawMessage) (x Expanded, ok bool, err error)

	StillValid(ctx context.Context, v Validity, params json.RawMessage) (bool, error)

	NotAfter(params json.RawMessage) (t time.Time, ok bool, err error)

	Spawn(ctx context.Context, r Resolver, params json.RawMessage, req PageRequest) (SpawnPage, error)

	ExampleParams() (json.RawMessage, any, error)

	ExampleLoaded() Loaded
	validate() []error
}

type SpawnPage struct {
	Items []Spawned
	Next  uuid.UUID
	Done  bool
}

type Spawned struct {
	ID     uuid.UUID
	Params json.RawMessage
}

const MaxIdempotencyKeyLen = 200

func scopedKey(typeName, source string) string {
	key := typeName + ":" + source
	if len(key) <= MaxIdempotencyKeyLen {
		return key
	}
	sum := sha256.Sum256([]byte(source))
	return typeName + ":" + hex.EncodeToString(sum[:])
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func Define[P any](d Definition[P]) Entry { return &entry[P]{d: d} }

type entry[P any] struct{ d Definition[P] }

func (e *entry[P]) Spec() Spec {
	d := e.d
	return Spec{
		Name: d.Name, Audiences: slices.Clone(d.Audiences), Fanout: d.Fanout, Category: d.Category, Presentation: d.Presentation, StateHint: d.StateHint,
		Channels: slices.Clone(d.Channels), IdempotencySource: d.IdempotencySource, Aggregatable: d.Aggregatable,
		Broadcast: d.Broadcast != nil, Child: childName(d.Broadcast), Spawned: d.Spawned, Revalidates: d.StillValid != nil,
	}
}

func childName[P any](b *Broadcast[P]) string {
	if b == nil {
		return ""
	}
	return b.Child
}

func (e *entry[P]) decode(params json.RawMessage) (P, error) {
	var p P
	if err := json.Unmarshal(params, &p); err != nil {
		return p, fmt.Errorf("%w：通知型別 %s 的參數快照解碼失敗：%w", ErrBadParams, e.d.Name, err)
	}
	return p, nil
}

func (e *entry[P]) IdempotencyKey(params json.RawMessage) (string, error) {
	p, err := e.decode(params)
	if err != nil {
		return "", err
	}
	return e.idempotencyKey(p)
}

func (e *entry[P]) notFanout() error {
	if e.d.Fanout {
		return fmt.Errorf("通知型別 %s 是 fan-out 型別，不經意圖管線", e.d.Name)
	}
	return nil
}

func (e *entry[P]) idempotencyKey(p P) (string, error) {
	if err := e.notFanout(); err != nil {
		return "", err
	}
	if e.d.Spawned {
		return "", fmt.Errorf("通知型別 %s 只由 fan-out 建立，冪等鍵由派送決定，不能直接登記", e.d.Name)
	}
	if e.d.IdempotencyKey == nil {
		return "", fmt.Errorf("通知型別 %s 沒有冪等鍵來源", e.d.Name)
	}
	id := e.d.IdempotencyKey(p)
	if id == "" {
		return "", fmt.Errorf("通知型別 %s 的冪等鍵來源是空的", e.d.Name)
	}
	return scopedKey(e.d.Name, id), nil
}

func (e *entry[P]) OccurredAt(params json.RawMessage) (time.Time, error) {
	p, err := e.decode(params)
	if err != nil {
		return time.Time{}, err
	}
	return e.occurredAt(p)
}

func (e *entry[P]) occurredAt(p P) (time.Time, error) {
	if err := e.notFanout(); err != nil {
		return time.Time{}, err
	}
	if e.d.Spawned {
		return time.Time{}, fmt.Errorf("通知型別 %s 只由 fan-out 建立，事件時間沿用母意圖", e.d.Name)
	}
	if e.d.OccurredAt == nil {
		return time.Time{}, fmt.Errorf("通知型別 %s 沒有事件時間來源", e.d.Name)
	}
	t := e.d.OccurredAt(p)
	if t.IsZero() {
		return time.Time{}, fmt.Errorf("通知型別 %s 的事件時間是空的", e.d.Name)
	}
	return t, nil
}

func (e *entry[P]) Render(l uitext.Locale, params json.RawMessage) (Rendered, error) {
	return e.RenderLoaded(l, params, Loaded{})
}

func (e *entry[P]) Load(ctx context.Context, src Sources, params []json.RawMessage) ([]Loaded, []error, error) {
	loaded := make([]Loaded, len(params))
	rowErrs := make([]error, len(params))
	if e.d.Load == nil {
		return loaded, rowErrs, nil
	}
	ps := make([]P, 0, len(params))
	idx := make([]int, 0, len(params))
	for i, raw := range params {
		p, err := e.decode(raw)
		if err != nil {
			rowErrs[i] = err
			continue
		}
		ps = append(ps, p)
		idx = append(idx, i)
	}
	if len(ps) == 0 {
		return loaded, rowErrs, nil
	}
	got, err := e.d.Load(ctx, src, ps)
	if err != nil {
		return nil, nil, fmt.Errorf("通知型別 %s 解析參數失敗：%w", e.d.Name, err)
	}
	if len(got) != len(ps) {
		return nil, nil, fmt.Errorf("通知型別 %s 的 Load 回了 %d 筆，要 %d 筆", e.d.Name, len(got), len(ps))
	}
	for k, i := range idx {
		loaded[i] = got[k]
	}
	return loaded, rowErrs, nil
}

func (e *entry[P]) RenderLoaded(l uitext.Locale, params json.RawMessage, ld Loaded) (Rendered, error) {
	p, err := e.decode(params)
	if err != nil {
		return Rendered{}, err
	}
	return e.render(l, p, ld)
}

func (e *entry[P]) text(l uitext.Locale, p P, ld Loaded) (Content, error) {
	if e.d.TextLoaded != nil {
		return e.d.TextLoaded(l, p, ld)
	}
	if e.d.Text == nil {
		return Content{}, fmt.Errorf("通知型別 %s 沒有文案", e.d.Name)
	}
	return e.d.Text(l, p)
}

func (e *entry[P]) render(l uitext.Locale, p P, ld Loaded) (Rendered, error) {
	d := e.d
	c, err := e.text(l, p, ld)
	if err != nil {
		return Rendered{}, fmt.Errorf("通知型別 %s 組字失敗：%w", d.Name, err)
	}
	l, err = c.locale()
	if err != nil {
		return Rendered{}, fmt.Errorf("通知型別 %s：%w", d.Name, err)
	}
	r := Rendered{Title: c.Title.String(), Body: c.Body.String(), Presentation: d.Presentation, StateHint: d.StateHint, Locale: l}
	r.DeepLink = localizedLink(l, e.deepLink(p, ld))
	if d.ImageKey != nil {
		r.ImageKey = d.ImageKey(p)
	}
	r.AggregationKey = e.aggregationKey(p)
	if d.Actors != nil {
		r.ActorAccounts = d.Actors(p)
	}
	return r, nil
}

func (e *entry[P]) deepLink(p P, ld Loaded) string {
	switch {
	case e.d.DeepLinkLoaded != nil:
		return e.d.DeepLinkLoaded(p, ld)
	case e.d.DeepLink != nil:
		return e.d.DeepLink(p)
	}
	return ""
}

func localizedLink(l uitext.Locale, link string) string {
	if link == "" || l != uitext.EN {
		return link
	}
	return "/en" + link
}

func (e *entry[P]) Resolve(params json.RawMessage) (Resolved, error) {
	p, err := e.decode(params)
	if err != nil {
		return Resolved{}, err
	}
	return e.resolve(p)
}

func (e *entry[P]) resolve(p P) (Resolved, error) {
	d := e.d
	if err := e.notFanout(); err != nil {
		return Resolved{}, err
	}
	if d.Recipient == nil {
		return Resolved{}, fmt.Errorf("通知型別 %s 沒有收件人解析", d.Name)
	}
	r := d.Recipient(p)
	if r.AccountID.IsZero() {
		return Resolved{}, fmt.Errorf("通知型別 %s 的參數沒有收件帳號", d.Name)
	}
	if (d.Audiences[0] == model.AudienceStore) != (!r.StoreID.IsZero()) {
		return Resolved{}, fmt.Errorf("通知型別 %s：受眾 %s 的收件人 StoreID 是 %s（STORE 一定有、BUYER 一定沒有）", d.Name, d.Audiences[0], r.StoreID)
	}
	out := Resolved{Recipient: r}
	out.AggregationKey = e.aggregationKey(p)
	if d.Actors != nil {
		out.ActorAccounts = d.Actors(p)
	}
	return out, nil
}

func (e *entry[P]) Expand(ctx context.Context, r Resolver, params json.RawMessage) (Expanded, bool, error) {
	p, err := e.decode(params)
	if err != nil {
		return Expanded{}, false, err
	}
	d := e.d
	if d.Expand == nil {
		res, err := e.resolve(p)
		if err != nil {
			return Expanded{}, false, fmt.Errorf("%w：%w", ErrBadParams, err)
		}
		return Expanded{Resolved: res}, true, nil
	}
	if err := e.notFanout(); err != nil {
		return Expanded{}, false, fmt.Errorf("%w：%w", ErrBadParams, err)
	}
	x, err := d.Expand(ctx, r, p)
	if err != nil {
		return Expanded{}, false, permanent(err)
	}
	if x == nil {
		return Expanded{}, false, nil
	}
	if err := x.validate(d.Audiences[0]); err != nil {
		return Expanded{}, false, fmt.Errorf("通知型別 %s：%w", d.Name, err)
	}
	out := Expanded{Resolved: Resolved{Recipient: x.Recipient, AggregationKey: e.aggregationKey(p)}, Actors: x.Actors}
	selfID := x.BuyerID.UUID()
	if d.Audiences[0] == model.AudienceStore {
		selfID = x.Recipient.StoreID.UUID()
	}
	out.Self = NewPrincipal(d.Audiences[0], selfID)
	for _, a := range x.Actors {
		if !a.AccountID.IsZero() {
			out.ActorAccounts = append(out.ActorAccounts, a.AccountID)
		}
	}
	return out, true, nil
}

func (e *entry[P]) StillValid(ctx context.Context, v Validity, params json.RawMessage) (bool, error) {
	if e.d.StillValid == nil {
		return true, nil
	}
	p, err := e.decode(params)
	if err != nil {
		return false, err
	}
	ok, err := e.d.StillValid(ctx, v, p)
	return ok, permanent(err)
}

func (e *entry[P]) NotAfter(params json.RawMessage) (time.Time, bool, error) {
	if e.d.NotAfter == nil {
		return time.Time{}, false, nil
	}
	p, err := e.decode(params)
	if err != nil {
		return time.Time{}, false, err
	}
	t, ok := e.d.NotAfter(p)
	return t, ok, nil
}

func (e *entry[P]) Spawn(ctx context.Context, r Resolver, params json.RawMessage, req PageRequest) (SpawnPage, error) {
	p, err := e.decode(params)
	if err != nil {
		return SpawnPage{}, err
	}
	b := e.d.Broadcast
	if b == nil {
		return SpawnPage{}, fmt.Errorf("%w：通知型別 %s 不是 fan-out 母意圖", ErrBadParams, e.d.Name)
	}
	if req.Limit < 1 || req.Limit > MaxFollowerPage {
		return SpawnPage{}, fmt.Errorf("%w：fan-out 的頁要求不合法（游標 %s、每頁 %d，上限 %d）", ErrBadParams, req.After, req.Limit, MaxFollowerPage)
	}
	page, err := b.Targets(ctx, r, p, req)
	if err != nil {
		return SpawnPage{}, fmt.Errorf("通知型別 %s 展開收件人失敗：%w", e.d.Name, permanent(err))
	}
	if len(page.Targets) > req.Limit {
		return SpawnPage{}, fmt.Errorf("%w：通知型別 %s 一頁回了 %d 個收件人，超過要求的 %d", ErrBadParams, e.d.Name, len(page.Targets), req.Limit)
	}
	out := SpawnPage{Items: make([]Spawned, len(page.Targets)), Next: page.Next, Done: page.Done}
	prev := req.After
	for i, t := range page.Targets {
		if t.ID.Compare(prev) <= 0 {
			return SpawnPage{}, fmt.Errorf("%w：通知型別 %s 的收件人 ID 要大於游標且遞增（%s 之後是 %s）", ErrBadParams, e.d.Name, prev, t.ID)
		}
		prev = t.ID
		raw, err := json.Marshal(t.Params)
		if err != nil {
			return SpawnPage{}, fmt.Errorf("%w：通知型別 %s 的子參數無法序列化：%w", ErrBadParams, e.d.Name, err)
		}
		out.Items[i] = Spawned{ID: t.ID, Params: raw}
	}
	if !page.Done && (page.Next.Compare(req.After) <= 0 || page.Next.Compare(prev) < 0) {
		return SpawnPage{}, fmt.Errorf("%w：通知型別 %s 的下一頁游標 %s 沒有越過這頁（%s 之後、最後一個收件人 %s）", ErrBadParams, e.d.Name, page.Next, req.After, prev)
	}
	return out, nil
}

func (e *entry[P]) aggregationKey(p P) string {
	if e.d.AggregationKey == nil {
		return ""
	}
	k := e.d.AggregationKey(p)
	if k == "" {
		return ""
	}
	return scopedKey(e.d.Name, k)
}

func (e *entry[P]) ExampleParams() (json.RawMessage, any, error) {
	raw, err := json.Marshal(e.d.Example)
	return raw, e.d.Example, err
}

func (e *entry[P]) ExampleLoaded() Loaded { return e.d.ExampleLoaded }

func (e *entry[P]) validate() []error {
	d := e.d
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("通知型別 %q："+format, append([]any{d.Name}, a...)...))
	}
	if !namePattern.MatchString(d.Name) {
		bad("名稱要是 lower_snake")
	}
	if d.Broadcast != nil {
		return append(errs, e.validateBroadcast()...)
	}
	audiencesOK := len(d.Audiences) > 0 && (d.Fanout || len(d.Audiences) == 1)
	if !audiencesOK {
		bad("走意圖管線的型別剛好一個受眾，fan-out 型別至少一個（現在 %v）", d.Audiences)
	}
	for i, a := range d.Audiences {
		if !slices.Contains(model.Audiences(), a) {
			bad("受眾 %q 不是 BUYER 或 STORE", a)
			audiencesOK = false
		} else if slices.Contains(d.Audiences[:i], a) {
			bad("受眾 %q 重複", a)
			audiencesOK = false
		}
	}
	if !model.ValidCategory(d.Category) {
		bad("偏好分類 %q 不在 D4 清單", d.Category)
	} else {
		for _, a := range d.Audiences {
			if !model.ValidCategoryFor(a, d.Category) {
				bad("偏好分類 %q 不屬於受眾 %q", d.Category, a)
			}
		}
	}
	if !slices.Contains(model.Presentations(), d.Presentation) {
		bad("呈現分類 %q 不在 D6 清單", d.Presentation)
	}
	if d.StateHint != model.StateHintNone && !slices.Contains(model.StateHints(), d.StateHint) {
		bad("狀態重讀提示 %q 不在 D6 清單", d.StateHint)
	}
	if len(d.Channels) == 0 {
		bad("沒有宣告渠道")
	}
	seen := map[model.Channel]bool{}
	for _, ch := range d.Channels {
		if !slices.Contains(model.Channels(), ch) {
			bad("渠道 %q 不存在", ch)
		}
		if seen[ch] {
			bad("渠道 %q 重複", ch)
		}
		seen[ch] = true
	}
	switch {
	case d.Fanout:
		if d.IdempotencyKey != nil || d.OccurredAt != nil || d.Recipient != nil || d.Expand != nil || d.Spawned || d.Aggregatable {
			bad("fan-out 型別不經意圖管線，不能有冪等鍵、事件時間、收件人、Expand、Spawned 或聚合")
		}
	case d.Spawned:
		if d.Expand == nil {
			bad("Spawned 型別的收件人在 worker 端解析，一定要有 Expand")
		}
		if d.IdempotencyKey != nil || d.OccurredAt != nil || d.IdempotencySource != "" || d.Recipient != nil || d.Actors != nil {
			bad("Spawned 型別的冪等鍵由派送決定、事件時間沿用母意圖，不能有 IdempotencyKey、IdempotencySource、OccurredAt、Recipient 或 Actors")
		} else if d.Expand != nil && audiencesOK {
			errs = append(errs, e.checkExampleExpands()...)
		}
	default:
		if d.IdempotencySource == "" || d.IdempotencyKey == nil {
			bad("沒有冪等鍵來源（IdempotencySource 與 IdempotencyKey 都要有）")
		} else if _, err := e.idempotencyKey(d.Example); err != nil {
			bad("範例參數取不出冪等鍵：%v", err)
		}
		if _, err := e.occurredAt(d.Example); err != nil {
			bad("範例參數取不出事件時間：%v", err)
		}
		switch {
		case d.Expand != nil:
			if d.Recipient != nil || d.Actors != nil {
				bad("有 Expand 的型別收件人與 actor 都在 worker 端解析，不能同時有 Recipient 或 Actors")
			} else if audiencesOK {
				errs = append(errs, e.checkExampleExpands()...)
			}
		case audiencesOK:
			if _, err := e.resolve(d.Example); err != nil {
				bad("範例參數解析不出收件人：%v", err)
			}
		}
	}
	if d.Aggregatable != (d.AggregationKey != nil) {
		bad("聚合鍵只能在宣告可聚合的型別，而且可聚合的型別一定要有聚合鍵（Aggregatable=%v、AggregationKey 有值=%v）", d.Aggregatable, d.AggregationKey != nil)
	} else if d.AggregationKey != nil && d.AggregationKey(d.Example) == "" {
		bad("範例參數的聚合鍵是空的")
	}
	if d.DeepLink != nil && d.DeepLinkLoaded != nil {
		bad("DeepLink 與 DeepLinkLoaded 只能有一個")
	}
	if link := e.deepLink(d.Example, d.ExampleLoaded); link != "" && (!strings.HasPrefix(link, "/") || strings.HasPrefix(link, "//") || strings.HasPrefix(link, "/en/") || link == "/en") {
		bad("範例的深連結 %q 要是不含語系前綴的 website 相對路徑", link)
	}
	switch {
	case (d.Text == nil) == (d.TextLoaded == nil):
		bad("Text 與 TextLoaded 要有且只有一個")
	case (d.Load != nil) != (d.TextLoaded != nil || d.DeepLinkLoaded != nil):
		bad("Load 要與 TextLoaded 或 DeepLinkLoaded 成對")
	default:
		for _, l := range []uitext.Locale{uitext.ZhTW, uitext.EN} {
			want := l
			if d.FixedLocale != "" {
				want = d.FixedLocale
			}
			c, err := e.text(l, d.Example, d.ExampleLoaded)
			if err != nil || c.Title.String() == "" || c.Body.String() == "" {
				bad("語系 %s 的範例組不出標題與內文（%v）", l, err)
				continue
			}
			if got, err := c.locale(); err != nil {
				bad("語系 %s 的範例：%v", l, err)
			} else if got != want {
				bad("語系 %s 的範例實際用了 %s，預期 %s；en 沒有文字不能退回中文", l, got, want)
			}
		}
	}
	return errs
}

type echoResolver struct{}

func echo[I comparable](in []I) map[I]ids.AccountID {
	out := make(map[I]ids.AccountID, len(in))
	for _, id := range in {
		out[id] = ids.New[ids.AccountID](uuid.NewV7)
	}
	return out
}

func (r echoResolver) BuyerAccounts(_ context.Context, ids []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return echo(ids), nil
}

func (r echoResolver) StoreAccounts(_ context.Context, ids []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
	return echo(ids), nil
}

func (echoResolver) StoreSuspended(context.Context, ids.StoreID) (bool, error) { return false, nil }

func (echoResolver) BuyersBlockedBetween(context.Context, ids.BuyerID, ids.BuyerID) (bool, error) {
	return false, nil
}
func (echoResolver) BuyerBlocksStore(context.Context, ids.BuyerID, ids.StoreID) (bool, error) {
	return false, nil
}
func (echoResolver) StoreBlocksBuyer(context.Context, ids.StoreID, ids.BuyerID) (bool, error) {
	return false, nil
}
func (echoResolver) StoreFollowers(context.Context, ids.StoreID, ids.BuyerID, int, time.Time) ([]FollowerRef, error) {
	return nil, nil
}

func (echoResolver) CaseReporters(context.Context, ids.CaseID, model.Audience, uuid.UUID, int) ([]ReporterRef, error) {
	return nil, nil
}

func (e *entry[P]) checkExampleExpands() []error {
	d := e.d
	bad := func(format string, a ...any) []error {
		return []error{fmt.Errorf("通知型別 %q："+format, append([]any{d.Name}, a...)...)}
	}
	x, err := d.Expand(context.Background(), echoResolver{}, d.Example)
	if err != nil {
		return bad("範例參數展開失敗：%v", err)
	}
	if x == nil {
		return bad("範例參數展開不出收件人（Expand 回 nil）")
	}
	if err := x.validate(d.Audiences[0]); err != nil {
		return bad("範例參數的展開結果不合法：%v", err)
	}
	return nil
}

func (e *entry[P]) validateBroadcast() []error {
	d := e.d
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("通知型別 %q："+format, append([]any{d.Name}, a...)...))
	}
	if d.IdempotencySource == "" || d.IdempotencyKey == nil {
		bad("沒有冪等鍵來源（IdempotencySource 與 IdempotencyKey 都要有）")
	} else if _, err := e.idempotencyKey(d.Example); err != nil {
		bad("範例參數取不出冪等鍵：%v", err)
	}
	if _, err := e.occurredAt(d.Example); err != nil {
		bad("範例參數取不出事件時間：%v", err)
	}
	if !namePattern.MatchString(d.Broadcast.Child) || d.Broadcast.Child == d.Name {
		bad("子型別名稱 %q 不合法（要是另一個 lower_snake 型別）", d.Broadcast.Child)
	}
	if d.Broadcast.Targets == nil {
		bad("fan-out 沒有 Targets")
	}
	if d.Fanout || d.Spawned || d.Recipient != nil || d.Expand != nil || d.StillValid != nil || d.NotAfter != nil || d.Actors != nil || d.Aggregatable || d.AggregationKey != nil ||
		len(d.Audiences) > 0 || len(d.Channels) > 0 || d.Text != nil || d.TextLoaded != nil || d.Load != nil || d.DeepLinkLoaded != nil {
		bad("fan-out 母意圖不產生收件匣列，不能有受眾、渠道、文案、收件人、Expand、actor、聚合、Fanout 或 Spawned")
	}
	if d.Category != "" || d.Presentation != "" || d.StateHint != model.StateHintNone || d.FixedLocale != "" || d.DeepLink != nil || d.ImageKey != nil ||
		d.ExampleLoaded != (Loaded{}) {
		bad("fan-out 母意圖不呈現給使用者，不能有偏好分類、呈現分類、狀態重讀提示、固定語系、深連結、圖片或 ExampleLoaded")
	}
	return errs
}

func Validate(e Entry) []error { return e.validate() }

func All() []Entry { return slices.Clone(all) }

func Lookup(name string) (Entry, bool) {
	for _, e := range all {
		if e.Spec().Name == name {
			return e, true
		}
	}
	return nil, false
}

type Registry struct{}

func (Registry) Lookup(name string) (Entry, bool) { return Lookup(name) }
