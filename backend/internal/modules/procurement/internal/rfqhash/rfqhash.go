package rfqhash

import "time"

const SchemaV1 = "v1"

func Date(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}
