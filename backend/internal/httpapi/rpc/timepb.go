package rpc

import (
	"time"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"

	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func OptionalTime(t *timestamppb.Timestamp) *time.Time {
	if t == nil {
		return nil
	}
	v := t.AsTime()
	return &v
}

func OptionalTimestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}

func ProtoDate(t time.Time) *date.Date {
	y, m, d := t.Date()
	return &date.Date{Year: int32(y), Month: int32(m), Day: int32(d)} //nolint:gosec // 年月日在 int32 範圍內
}

func ToDeadline(d *seller.Deadline) *commonpb.Deadline {
	if d == nil {
		return nil
	}
	return &commonpb.Deadline{StartTime: timestamppb.New(d.Start), DueTime: timestamppb.New(d.Due)}
}
