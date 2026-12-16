package model

import (
	"time"

	"uuid"
)

var (
	descStartTime = time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC)
	descStartID   = uuid.UUID{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	ascStartTime  = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC)
	ascStartID    = uuid.UUID{}
)

func DescStart() (time.Time, uuid.UUID) { return descStartTime, descStartID }
func AscStart() (time.Time, uuid.UUID)  { return ascStartTime, ascStartID }

func (c *PostCursor) Key() (time.Time, uuid.UUID) {
	if c == nil {
		return DescStart()
	}
	return c.PublishedAt, c.ID
}

func (c *CreatedPostCursor) Key() (time.Time, uuid.UUID) {
	if c == nil {
		return DescStart()
	}
	return c.CreatedAt, c.ID
}

func (c *SanctionCursor) Key() (time.Time, uuid.UUID) {
	if c == nil {
		return DescStart()
	}
	return c.CreatedAt, c.ID
}

func (c *HiddenCursor) Key() (time.Time, uuid.UUID) {
	if c == nil {
		return DescStart()
	}
	return c.HiddenAt, c.HideID
}

func (c *CommentCursor) Key() (time.Time, uuid.UUID) {
	if c == nil {
		return AscStart()
	}
	return c.CreatedAt, c.ID
}
