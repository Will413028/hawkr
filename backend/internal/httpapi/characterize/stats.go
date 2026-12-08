package characterize

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	httpseller "github.com/Will413028/hawkr/backend/internal/httpapi/seller"
)

type noFollowers struct{}

func (noFollowers) SubscriberCounts(context.Context, []int64) (map[int64]int64, error) {
	return nil, nil
}

type noRatings struct{}

func (noRatings) StoreRatingStats(context.Context, []int64) (map[int64]httpseller.RatingStats, error) {
	return nil, nil
}

func Stats(t testing.TB) *httpseller.StatsSource {
	t.Helper()
	s, err := httpseller.NewStatsSource(noFollowers{}, noRatings{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func WebOrigin(t testing.TB) rpc.WebOrigin {
	t.Helper()
	w, err := rpc.NewWebOrigin("https://web.example.test")
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func Images(t testing.TB) rpc.Images {
	t.Helper()
	i, err := rpc.NewImages("https://media.example.test")
	if err != nil {
		t.Fatal(err)
	}
	return i
}
