package filebody

import (
	"io"
	"log/slog"
	"net/http"
)

func Send(w http.ResponseWriter, r *http.Request, log *slog.Logger, body io.Reader) {
	cw := &clientWriter{w: w}
	_, err := io.Copy(cw, body)
	if err == nil {
		return
	}
	if cw.err != nil {
		log.InfoContext(r.Context(), "file.client_aborted", "error", err)
	} else {
		log.ErrorContext(r.Context(), "file.source_read_failed", "error", err)
	}
	panic(http.ErrAbortHandler)
}

type clientWriter struct {
	w   io.Writer
	err error
}

func (c *clientWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	if err != nil {
		c.err = err
	}
	return n, err
}
