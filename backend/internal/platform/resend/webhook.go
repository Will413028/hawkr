package resend

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const SignatureTolerance = 5 * time.Minute

var ErrSignature = errors.New("resend：簽章驗證失敗")

var ErrMalformed = errors.New("resend：事件格式不合")

const (
	EventBounced    = "email.bounced"
	EventComplained = "email.complained"
)

type Event struct {
	ID   string
	Type string
	To   []string

	BounceType string
}

func (e Event) Suppresses() bool {
	switch e.Type {
	case EventComplained:
		return true
	case EventBounced:
		return e.BounceType == "Permanent"
	}
	return false
}

func Verify(secret string, header http.Header, body []byte, now time.Time) (Event, error) {
	id, ts, sigs := header.Get("svix-id"), header.Get("svix-timestamp"), header.Get("svix-signature")
	if id == "" || ts == "" || sigs == "" {
		return Event{}, fmt.Errorf("%w：缺少標頭", ErrSignature)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(secret, "whsec_"))
	if err != nil || len(key) == 0 {
		return Event{}, fmt.Errorf("%w：密鑰格式不合", ErrSignature)
	}
	sec, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return Event{}, fmt.Errorf("%w：時間戳", ErrSignature)
	}
	if d := now.Sub(time.Unix(sec, 0)); d > SignatureTolerance || d < -SignatureTolerance {
		return Event{}, fmt.Errorf("%w：時間戳超出容許", ErrSignature)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + ts + "."))
	mac.Write(body)
	want := mac.Sum(nil)
	ok := false
	for _, part := range strings.Fields(sigs) {
		v, sig, found := strings.Cut(part, ",")
		if !found || v != "v1" {
			continue
		}
		got, err := base64.StdEncoding.DecodeString(sig)
		if err == nil && hmac.Equal(got, want) {
			ok = true
		}
	}
	if !ok {
		return Event{}, ErrSignature
	}
	ev, err := ParseEvent(body)
	if err != nil {
		return Event{}, err
	}
	ev.ID = id
	return ev, nil
}

func ParseEvent(body []byte) (Event, error) {
	var raw struct {
		Type string `json:"type"`
		Data struct {
			To     []string `json:"to"`
			Bounce struct {
				Type string `json:"type"`
			} `json:"bounce"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Event{}, fmt.Errorf("%w：%w", ErrMalformed, err)
	}
	if raw.Type == "" {
		return Event{}, fmt.Errorf("%w：缺少 type", ErrMalformed)
	}
	return Event{Type: raw.Type, To: raw.Data.To, BounceType: raw.Data.Bounce.Type}, nil
}
