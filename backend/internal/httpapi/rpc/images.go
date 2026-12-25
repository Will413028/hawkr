package rpc

import (
	"fmt"
	"net/url"
	"strings"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type Images struct {
	origin string
}

func NewImages(origin string) (Images, error) {
	o, err := parseOrigin("MEDIA_ORIGIN", origin, "https://media.example.com")
	if err != nil {
		return Images{}, err
	}
	return Images{origin: o}, nil
}

func parseOrigin(name, origin, example string) (string, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%s %q 必須只有 scheme 與 host，例如 %s", name, origin, example)
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return "", fmt.Errorf("%s %q 必須是 https（本機的 localhost、127.0.0.1 可以用 http）", name, origin)
	}
	return u.Scheme + "://" + u.Host, nil
}

func (i Images) IsZero() bool { return i.origin == "" }

func (i Images) Image(key string) *commonpb.Image {
	if key == "" {
		return nil
	}
	return &commonpb.Image{UriTemplate: i.origin + "/i/{preset}/" + key}
}

const PushImagePreset = "card"

func (i Images) URL(key, preset string) string {
	if key == "" {
		return ""
	}
	return i.Prefix(preset) + key
}

func (i Images) Prefix(preset string) string { return i.origin + "/i/" + preset + "/" }

func ObjectKey(key string) error {
	if strings.HasPrefix(key, "http://") || strings.HasPrefix(key, "https://") {
		return apperr.DeveloperOnly(apperr.KindUnavailable, "the image source returned no object key")
	}
	return nil
}
