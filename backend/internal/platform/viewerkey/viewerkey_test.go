package viewerkey

import (
	"bytes"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestDigestSeparatesEveryField(t *testing.T) {
	salt := bytes.Repeat([]byte{1}, saltSize)
	base := Visitor{IP: "203.0.113.7", UserAgent: "Mozilla/5.0"}
	account := Visitor{AccountID: idfixture.Account(42), IP: "203.0.113.7", UserAgent: "Mozilla/5.0"}
	seen := map[string]string{}
	for name, sum := range map[string][]byte{
		"訪客":          digest(salt, PurposePostView, "p1", base),
		"訪客換內容":       digest(salt, PurposePostView, "p2", base),
		"訪客換用途":       digest(salt, "other", "p1", base),
		"訪客換 IP":      digest(salt, PurposePostView, "p1", Visitor{IP: "203.0.113.8", UserAgent: base.UserAgent}),
		"訪客換 UA":      digest(salt, PurposePostView, "p1", Visitor{IP: base.IP, UserAgent: "curl/8"}),
		"帳號":          digest(salt, PurposePostView, "p1", account),
		"帳號換內容":       digest(salt, PurposePostView, "p2", account),
		"帳號換用途":       digest(salt, "other", "p1", account),
		"另一個帳號":       digest(salt, PurposePostView, "p1", Visitor{AccountID: idfixture.Account(43)}),
		"換 salt":      digest(bytes.Repeat([]byte{2}, saltSize), PurposePostView, "p1", base),
		"欄位邊界甲":       digest(salt, PurposePostView, "p1", Visitor{IP: "ab", UserAgent: "c"}),
		"欄位邊界乙":       digest(salt, PurposePostView, "p1", Visitor{IP: "a", UserAgent: "bc"}),
		"欄位邊界含 NUL 甲": digest(salt, PurposePostView, "p1", Visitor{IP: "a\x00b", UserAgent: "c"}),
		"欄位邊界含 NUL 乙": digest(salt, PurposePostView, "p1", Visitor{IP: "a", UserAgent: "b\x00c"}),
		"用途與內容邊界甲":    digest(salt, "ab", "c", base),
		"用途與內容邊界乙":    digest(salt, "a", "bc", base),
		"訪客的值長得像帳號":   digest(salt, PurposePostView, "p1", Visitor{IP: "account", UserAgent: "42"}),
	} {
		if len(sum) != 32 {
			t.Fatalf("%s：長度 %d", name, len(sum))
		}
		if other, ok := seen[string(sum)]; ok {
			t.Fatalf("%s 與 %s 的雜湊相同", name, other)
		}
		seen[string(sum)] = name
	}
	if !bytes.Equal(digest(salt, PurposePostView, "p1", account), digest(salt, PurposePostView, "p1", Visitor{AccountID: idfixture.Account(42), IP: "198.51.100.1"})) {
		t.Fatal("登入者的雜湊與 IP、UA 無關")
	}
}

func TestPurgeRunsHourly(t *testing.T) {
	periodic := NewStore(Deps{DB: &db.DB{}, Now: time.Now}).PeriodicJobs()
	if len(periodic) != 1 || purgeInterval != time.Hour {
		t.Fatalf("清除每小時排一次：%d %s", len(periodic), purgeInterval)
	}
}

func TestDeclaredBotMatchesSelfReportedCrawlersOnly(t *testing.T) {
	for ua, want := range map[string]bool{
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)": true,
		"Mozilla/5.0 (compatible; Baiduspider/2.0)":                                true,
		"Mozilla/5.0 (compatible; Yahoo! Slurp)":                                   true,
		"SomeCrawler/1.0":                                                          true,
		"facebookexternalhit/1.1":                                                  true,
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1": false,
		"Mozilla/5.0 (Linux; Android 13; CUBOT KINGKONG 9) AppleWebKit/537.36 Mobile Safari/537.36":                                               false,
		"Mozilla/5.0 (Linux; Android 13; CUBOT KINGKONG 9) AppleWebKit/537.36 (compatible; Googlebot/2.1)":                                        true,
		"Hawkr/1.0 CFNetwork": false,
		"":                    false,
	} {
		if got := DeclaredBot(ua); got != want {
			t.Errorf("DeclaredBot(%q)=%t, want %t", ua, got, want)
		}
	}
}
