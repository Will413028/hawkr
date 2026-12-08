//go:build !integration

package worker

import (
	"os"
	"testing"

	"github.com/Will413028/hawkr/go-pkg/outbox"
)

var (
	testMetrics *Metrics
	testObsA    *outbox.Metrics
	testObsB    *outbox.Metrics
	testObsC    *outbox.Metrics
)

func TestMain(m *testing.M) {
	testMetrics = NewMetrics()
	testObsA = outbox.NewMetrics("test_invoice_issue")
	testObsB = outbox.NewMetrics("test_invoice_outbox")
	testObsC = outbox.NewMetrics("test_invoice_deadline")
	os.Exit(m.Run())
}
