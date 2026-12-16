package grpcclient

import (
	"testing"
	"time"
)

func TestTimeoutConstants_MatchCurrentCallSiteValues(t *testing.T) {
	cases := []struct {
		name string
		got  time.Duration
		want time.Duration
	}{
		{"Timeout3s", Timeout3s, 3 * time.Second},
		{"Timeout5s", Timeout5s, 5 * time.Second},
		{"Timeout10s", Timeout10s, 10 * time.Second},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s = %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}
