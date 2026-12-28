package preservation

import (
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func TestNewRejectsMissingRequiredDeps(t *testing.T) {
	t.Parallel()
	complete := func() Deps { return Deps{DB: &db.DB{}, Now: time.Now} }
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"DB":  func(d *Deps) { d.DB = nil },
		"Now": func(d *Deps) { d.Now = nil },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				message, _ := recover().(string)
				if !strings.Contains(message, name) {
					t.Errorf("缺 %s 時的 panic = %q", name, message)
				}
			}()
			d := complete()
			drop(&d)
			New(d)
		})
	}
}
