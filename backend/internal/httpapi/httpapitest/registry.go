//go:build integration

package httpapitest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
)

const companyDataset = "5F64D864-61CB-4D0D-8AD9-492047CC1EA6"

type Registry struct {
	URL string

	mu    sync.Mutex
	reg   gcis.Registration
	found bool
	down  bool
	calls int
}

func NewRegistry(t testing.TB) *Registry {
	t.Helper()
	r := &Registry{}
	server := httptest.NewServer(http.HandlerFunc(r.serve))
	t.Cleanup(server.Close)
	r.URL = server.URL
	return r
}

func (r *Registry) Found(reg gcis.Registration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reg, r.found, r.down = reg, true, false
}

func (r *Registry) NotFound() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.found, r.down = false, false
}

func (r *Registry) Down() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.down = true
}

func (r *Registry) Calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func (r *Registry) serve(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	company := strings.HasSuffix(req.URL.Path, companyDataset)
	if company {
		r.calls++
	}
	if r.down {
		http.Error(w, "down", http.StatusInternalServerError)
		return
	}
	records := []map[string]string{}
	if r.found && company {
		setup := ""
		if d := r.reg.SetupDate; !d.IsZero() {
			setup = fmt.Sprintf("%03d%02d%02d", d.Year()-1911, int(d.Month()), d.Day())
		}
		records = append(records, map[string]string{
			"Business_Accounting_NO": r.reg.TaxID, "Company_Name": r.reg.Name, "Company_Location": r.reg.Address,
			"Company_Setup_Date": setup, "Company_Status_Desc": r.reg.StatusText,
		})
	}
	_ = json.NewEncoder(w).Encode(records)
}
