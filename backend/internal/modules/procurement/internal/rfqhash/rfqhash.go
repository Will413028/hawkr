package rfqhash

import "time"

const SchemaV3 = "v3"

const ResponseSchemaV4 = "v4"

func Date(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}
