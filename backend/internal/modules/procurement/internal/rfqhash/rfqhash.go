package rfqhash

import "time"

const SchemaV2 = "v2"

func Date(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}
