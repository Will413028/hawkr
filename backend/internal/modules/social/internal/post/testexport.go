//go:build integration

package post

import (
	"time"
	"uuid"
)

func (l LockedSchedule) Describe() (scheduleID, postID uuid.UUID, publishAt time.Time) {
	return l.schedule.ID, l.schedule.PostID, l.schedule.PublishAt
}
