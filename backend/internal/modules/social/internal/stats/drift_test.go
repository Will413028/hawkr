package stats

import (
	"bytes"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/logging"
)

func TestDriftsStayReadableInTheLog(t *testing.T) {
	id := uuid.NewV4()
	var out bytes.Buffer
	logging.New(&out, "test").Warn("social.count_drift_repaired", "examples", []Drift{{Kind: "POST", ID: id, Before: []int64{3, 1}, After: []int64{2, 1}}})
	if want := "POST " + id.String() + " [3 1]-"; !strings.Contains(out.String(), want) {
		t.Fatalf("log = %s, want it to contain %q", out.String(), want)
	}
}
