package uitext

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

type Locale string

const (
	ZhTW Locale = "zh-TW"

	EN Locale = "en"
)

const DefaultLocale = ZhTW

type localeKey struct{}

func WithLocale(ctx context.Context, l Locale) context.Context {
	return context.WithValue(ctx, localeKey{}, l)
}

func LocaleFrom(ctx context.Context) Locale {
	if l, ok := ctx.Value(localeKey{}).(Locale); ok && l != "" {
		return l
	}
	return DefaultLocale
}

type requestedKey struct{}

func WithRequestedLocale(ctx context.Context, l Locale) context.Context {
	return context.WithValue(WithLocale(ctx, l), requestedKey{}, l)
}

func RequestedLocale(ctx context.Context) (Locale, bool) {
	l, ok := ctx.Value(requestedKey{}).(Locale)
	return l, ok && l != ""
}

type Text struct {
	locale Locale
	staff  bool
}

func For(l Locale) Text { return Text{locale: l} }

func Staff() Text { return Text{locale: ZhTW, staff: true} }

func (t Text) Locale() Locale {
	if t.locale == "" {
		return DefaultLocale
	}
	return t.locale
}

type Message struct {
	text   string
	locale Locale
	key    string
}

const (
	storedContentKey = "stored_content"
	testMessageKey   = "test_message"
)

func (m Message) String() string { return m.text }

func (m Message) Lang() Locale { return m.locale }

func (m Message) Key() string { return m.key }

func CatalogMessage(key string, l Locale, text string) Message {
	return Message{text: text, locale: l, key: key}
}

func StoredContent(l Locale, text string) Message {
	return Message{text: text, locale: l, key: storedContentKey}
}

func TestMessage(l Locale, text string) Message {
	return Message{text: text, locale: l, key: testMessageKey}
}

var dateTimeLayouts = map[Locale]string{ZhTW: "2006/01/02 15:04"}

func FormatDateTime(l Locale, t time.Time) string {
	layout, ok := dateTimeLayouts[l]
	if !ok {
		layout = dateTimeLayouts[DefaultLocale]
	}
	return t.In(twtime.Taipei).Format(layout)
}
