package domain

import (
	"time"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/timeutil"
)

const (
	StatutoryDeadlineDaysB2C = 2
	StatutoryDeadlineDaysB2B = 7
)

func StatutoryDeadline(invoiceDateTaipei time.Time, documentKind string) (time.Time, bool) {
	var days int
	switch documentKind {
	case codemeta.InvoiceDocumentKindB2c.Value:
		days = StatutoryDeadlineDaysB2C
	case codemeta.InvoiceDocumentKindB2b.Value:
		days = StatutoryDeadlineDaysB2B
	default:
		return time.Time{}, false
	}
	d := invoiceDateTaipei.In(timeutil.LocationTaipei)
	end := time.Date(d.Year(), d.Month(), d.Day()+days, 23, 59, 59, 0, timeutil.LocationTaipei)
	return end.UTC(), true
}
