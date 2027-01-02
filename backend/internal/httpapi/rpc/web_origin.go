package rpc

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type WebOrigin struct {
	origin string
}

func NewWebOrigin(origin string) (WebOrigin, error) {
	o, err := parseOrigin("PUBLIC_WEB_ORIGIN", origin, "https://www.example.com")
	if err != nil {
		return WebOrigin{}, err
	}
	return WebOrigin{origin: o}, nil
}

func (w WebOrigin) IsZero() bool { return w.origin == "" }

func (w WebOrigin) Origin() string { return w.origin }

func (w WebOrigin) URL(ref string) (string, error) {
	if strings.HasPrefix(ref, "/") && !strings.HasPrefix(ref, "//") {
		return w.origin + ref, nil
	}
	u, err := url.Parse(ref)
	if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		return ref, nil
	}
	return "", fmt.Errorf("網址 %q 不是站內路徑或絕對的 http(s) 網址", ref)
}

type ReturnPage int

const (
	ReturnPageCertification ReturnPage = iota + 1

	ReturnPageSellerApp

	ReturnPageEarnings
)

var ErrUnsupportedLocale = errors.New("rpc：不支援的網站語系")

var ErrUnknownReturnPage = errors.New("rpc：不認得的回跳頁")

func sitePrefix(locale uitext.Locale) (string, error) {
	switch locale {
	case uitext.ZhTW:
		return "", nil
	case uitext.EN:
		return "/en", nil
	}
	return "", fmt.Errorf("%w：%q", ErrUnsupportedLocale, locale)
}

func onboardingReturnPaths(page ReturnPage, locale uitext.Locale, storeID ids.StoreID) (done, expired string, err error) {
	prefix, err := sitePrefix(locale)
	if err != nil {
		return "", "", err
	}
	store := "&store=" + storeID.String()
	switch page {
	case ReturnPageCertification:
		base := prefix + CertificationPath
		return base + "?payment=return" + store, base + "?payment=refresh" + store, nil
	case ReturnPageEarnings:
		base := prefix + EarningsPath
		return base + "?payment=return" + store, base + "?payment=refresh" + store, nil
	case ReturnPageSellerApp:
		return SellerAppReturnPath + "?state=done" + store, SellerAppReturnPath + "?state=expired" + store, nil
	}
	return "", "", fmt.Errorf("%w：%d", ErrUnknownReturnPage, page)
}

const (
	CertificationPath   = "/seller-center/me/certifications"
	EarningsPath        = "/seller-center/earnings"
	SellerAppReturnPath = "/seller-app/payment-return"
)

func (w WebOrigin) OnboardingReturnURLs(page ReturnPage, locale uitext.Locale, storeID ids.StoreID) (done, expired string, err error) {
	d, e, err := onboardingReturnPaths(page, locale, storeID)
	if err != nil {
		return "", "", err
	}
	if done, err = w.URL(d); err != nil {
		return "", "", err
	}
	if expired, err = w.URL(e); err != nil {
		return "", "", err
	}
	return done, expired, nil
}
