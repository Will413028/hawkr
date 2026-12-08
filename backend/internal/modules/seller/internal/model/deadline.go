package model

import "time"

type Deadline struct {
	Start, Due time.Time
}
