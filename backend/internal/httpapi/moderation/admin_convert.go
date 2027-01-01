package moderation

import (
	"strconv"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
)

func toNote(n moderation.GovernanceNote) *modpb.GovernanceNote {
	out := &modpb.GovernanceNote{
		Id: n.ID.String(), Body: n.Body, CreatedByAdminId: n.AdminID.String(), CreateTime: timestamppb.New(n.CreatedAt),
	}
	if c := n.SeverityChange; c != nil {
		out.SeverityChange = &modpb.SeverityChange{
			FromSeverity: rpc.EnumToProto[pb.ViolationSeverity](c.From), ToSeverity: rpc.EnumToProto[pb.ViolationSeverity](c.To),
		}
	}
	return out
}

func caseInquiryEvidenceURI(inquiryID uuid.UUID, position int) string {
	return "/api/files/admin/moderation/case_inquiries/" + inquiryID.String() + "/evidence/" + strconv.Itoa(position)
}

func optionalAdminID(id uuid.UUID) string {
	if id == uuid.Nil() {
		return ""
	}
	return id.String()
}

func optionalID(id uuid.UUID) string {
	if id == uuid.Nil() {
		return ""
	}
	return id.String()
}

func toCaseInquiry(i moderation.AdminInquiry) *modpb.CaseInquiry {
	out := &modpb.CaseInquiry{
		Id: i.ID.String(), CaseId: i.CaseID.String(), StoreId: rpc.FormatID(i.StoreID),
		Kind: rpc.EnumToProto[modpb.CaseInquiryKind](i.Kind), Message: i.Message,
		CreateTime: timestamppb.New(i.CreatedAt), CreatedByAdminId: i.CreatedByAdminID.String(),
		State:          rpc.EnumToProto[modpb.CaseInquiryState](i.State()),
		CanRecordReply: len(i.Availability.RecordReply) == 0, CanWithdraw: len(i.Availability.Withdraw) == 0,
		ReplyEvidenceMax: moderation.MaxEvidence,
	}
	if i.Open() {
		out.ReplyDeadline = &commonpb.Deadline{StartTime: timestamppb.New(i.CreatedAt), DueTime: timestamppb.New(i.DueAt)}
	}
	if r := i.Reply; r != nil {
		out.Reply = &modpb.CaseInquiryReply{
			Body: r.Body, Channel: rpc.EnumToProto[modpb.CaseInquiryReplyChannel](r.Channel),
			ReceiveTime: timestamppb.New(r.ReceivedAt), RecordTime: timestamppb.New(r.RecordedAt), RecordedByAdminId: optionalAdminID(r.RecordedByAdminID), RepliedByAccountId: optionalID(r.RepliedByAccountID),
			Evidence: measurepb.ToEvidence(len(r.Evidence), func(n int) string { return caseInquiryEvidenceURI(i.ID, n) }),
		}
	}
	if w := i.Withdrawn; w != nil {
		out.WithdrawCause = rpc.EnumToProto[modpb.CaseInquiryWithdrawCause](w.Cause)
		out.WithdrawTime = timestamppb.New(w.At)
		out.WithdrawnByAdminId = w.AdminID.String()
	}
	return out
}
