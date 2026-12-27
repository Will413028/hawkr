package model

import (
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

func TestClockFollowsTheDeadlineRules(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return start.Add(time.Duration(h) * time.Hour) }
	open := func(c policy.Category) Clock {
		k, err := OpenClock(c, start)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	submit := func(k Clock, c policy.Category, h int) Clock {
		out, err := k.Submitted(c, at(h))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	change := func(k Clock, s policy.Severity, h int) Clock {
		out, err := k.SeverityChanged(s, at(h))
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	tests := []struct {
		name     string
		clock    Clock
		due      time.Time
		severity policy.Severity
		paused   *time.Time
	}{
		{"開案用該次類別的時限", open(policy.Spam), at(336), policy.SeverityLow, nil},
		{"食安四小時", open(policy.FoodSafety), at(4), policy.SeverityCritical, nil},
		{"較急的補充提前期限並提高嚴重度", submit(open(policy.Spam), policy.Fraud, 10), at(82), policy.SeverityHigh, nil},
		{"較寬的補充不延後期限也不降嚴重度", submit(open(policy.Fraud), policy.Spam, 10), at(72), policy.SeverityHigh, nil},
		{"補報食安從該次送出起算", submit(open(policy.Spam), policy.FoodSafety, 300), at(304), policy.SeverityCritical, nil},
		{"發詢問暫停，期限不變", open(policy.Spam).Inquired(at(10), false), at(336), policy.SeverityLow, ptr(at(10))},
		{"食安不暫停", open(policy.FoodSafety).Inquired(at(1), true), at(4), policy.SeverityCritical, nil},
		{"已暫停時保留第一次的起點", open(policy.Spam).Inquired(at(10), false).Inquired(at(20), false), at(336), policy.SeverityLow, ptr(at(10))},
		{"回覆後把暫停的時間加回", open(policy.Spam).Inquired(at(10), false).Resumed(at(30)), at(356), policy.SeverityLow, nil},
		{"暫停中的新送出先加回再取早", submit(open(policy.Spam).Inquired(at(10), false), policy.Spam, 30), at(356), policy.SeverityLow, nil},
		{"改嚴重度從那一刻重算", change(open(policy.Spam), policy.SeverityMedium, 5), at(173), policy.SeverityMedium, nil},
		{"改過後的新送出不提高嚴重度但仍可提前", submit(change(open(policy.Spam), policy.SeverityLow, 5), policy.Fraud, 6), at(78), policy.SeverityLow, nil},
		{"暫停中改嚴重度把起點移到現在", change(open(policy.Spam).Inquired(at(10), false), policy.SeverityHigh, 20), at(92), policy.SeverityHigh, ptr(at(20))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.clock
			if !got.DueAt.Equal(tt.due) || got.Severity != tt.severity {
				t.Errorf("due = %s severity = %s，要 %s %s", got.DueAt, got.Severity, tt.due, tt.severity)
			}
			if (got.PausedAt == nil) != (tt.paused == nil) || got.PausedAt != nil && !got.PausedAt.Equal(*tt.paused) {
				t.Errorf("paused = %v，要 %v", got.PausedAt, tt.paused)
			}
		})
	}
}

func ptr(t time.Time) *time.Time { return &t }
