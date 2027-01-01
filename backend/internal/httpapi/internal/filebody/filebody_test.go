package filebody_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/filebody"
	"github.com/Will413028/hawkr/backend/internal/platform/logging"
)

type goneClient struct{ http.ResponseWriter }

func (goneClient) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestSendTellsAClientAbortFromASourceFailure(t *testing.T) {
	broken := io.MultiReader(strings.NewReader("head"), iotest.ErrReader(errors.New("segment rejected")))
	cases := []struct {
		name  string
		w     http.ResponseWriter
		body  io.Reader
		event string
		level string
	}{
		{"complete", httptest.NewRecorder(), strings.NewReader("whole"), "", ""},
		{"client gone", goneClient{httptest.NewRecorder()}, strings.NewReader("whole"), "file.client_aborted", `"level":"INFO"`},
		{"source broken", httptest.NewRecorder(), broken, "file.source_read_failed", `"level":"ERROR"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			var aborted any
			func() {
				defer func() { aborted = recover() }()
				filebody.Send(c.w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil), logging.New(&out, "test"), c.body)
			}()
			if c.event == "" {
				if aborted != nil || out.Len() != 0 {
					t.Fatalf("aborted=%v log=%s", aborted, out.String())
				}
				return
			}
			if cause, ok := aborted.(error); !ok || !errors.Is(cause, http.ErrAbortHandler) {
				t.Fatalf("aborted = %v, want http.ErrAbortHandler", aborted)
			}
			if !strings.Contains(out.String(), c.event) || !strings.Contains(out.String(), c.level) {
				t.Fatalf("log = %s, want %s at %s", out.String(), c.event, c.level)
			}
		})
	}
}
