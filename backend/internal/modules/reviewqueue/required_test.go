package reviewqueue

import (
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func TestNewNamesEveryMissingDependency(t *testing.T) {
	t.Parallel()
	complete := func() Deps {
		return Deps{
			DB: &db.DB{},
		}
	}
	New(complete())
	for name, drop := range map[string]func(*Deps){
		"DB": func(d *Deps) { d.DB = nil },
	} {
		t.Run(name, func(t *testing.T) {
			d := complete()
			drop(&d)
			defer func() {
				if msg, _ := recover().(string); !strings.Contains(msg, "reviewqueue.New：Deps."+name+" ") {
					t.Errorf("缺 %s：panic = %q，預期啟動時就失敗並指名欄位", name, msg)
				}
			}()
			New(d)
		})
	}
}
