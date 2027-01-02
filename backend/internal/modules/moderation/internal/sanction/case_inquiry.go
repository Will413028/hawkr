package sanction

import (
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type InquiryKind string

const (
	InquiryKindRecords InquiryKind = "RECORDS"

	InquiryKindExplanation InquiryKind = "EXPLANATION"
)

func InquiryKindValues() []InquiryKind {
	return []InquiryKind{InquiryKindRecords, InquiryKindExplanation}
}

type InquiryReplyChannel string

const (
	InquiryChannelPhone     InquiryReplyChannel = "PHONE"
	InquiryChannelEmail     InquiryReplyChannel = "EMAIL"
	InquiryChannelMessaging InquiryReplyChannel = "MESSAGING"
	InquiryChannelOther     InquiryReplyChannel = "OTHER"

	InquiryChannelSellerCenter InquiryReplyChannel = "SELLER_CENTER"
)

func InquiryReplyChannelValues() []InquiryReplyChannel {
	return []InquiryReplyChannel{InquiryChannelPhone, InquiryChannelEmail, InquiryChannelMessaging, InquiryChannelOther, InquiryChannelSellerCenter}
}

func AdminRecordableChannels() []InquiryReplyChannel {
	return []InquiryReplyChannel{InquiryChannelPhone, InquiryChannelEmail, InquiryChannelMessaging, InquiryChannelOther}
}

type InquiryWithdrawCause string

const (
	InquiryWithdrawAdmin InquiryWithdrawCause = "ADMIN"

	InquiryWithdrawCaseClosed InquiryWithdrawCause = "CASE_CLOSED"
)

func InquiryWithdrawCauseValues() []InquiryWithdrawCause {
	return []InquiryWithdrawCause{InquiryWithdrawAdmin, InquiryWithdrawCaseClosed}
}

type InquiryState string

const (
	InquiryStateOpen InquiryState = "OPEN"

	InquiryStateReplied InquiryState = "REPLIED"

	InquiryStateWithdrawn InquiryState = "WITHDRAWN"
)

func InquiryStateValues() []InquiryState {
	return []InquiryState{InquiryStateOpen, InquiryStateReplied, InquiryStateWithdrawn}
}

const (
	InquiryDefaultDue = 72 * time.Hour

	InquiryMinDue = 24 * time.Hour
	InquiryMaxDue = 14 * 24 * time.Hour

	InquiryMessageMaxRunes = 2000
	InquiryReplyMaxRunes   = 4000
)

type CaseInquiry struct {
	ID               ids.CaseInquiryID
	CaseID           ids.CaseID
	StoreID          ids.StoreID
	Kind             InquiryKind
	Message          string
	CreatedAt        time.Time
	CreatedByAdminID ids.AdminID
	DueAt            time.Time
	Reply            *InquiryReply
	Withdrawn        *InquiryWithdrawal
}

type CaseInquiryCreated struct {
	OccurredAt time.Time
	EventID    uuid.UUID
	InquiryID  ids.CaseInquiryID
	CaseID     ids.CaseID
	StoreID    ids.StoreID
	AccountID  ids.AccountID
	Kind       InquiryKind
	DueAt      time.Time
}

type InquiryReply struct {
	Body               string
	Channel            InquiryReplyChannel
	ReceivedAt         time.Time
	RecordedAt         time.Time
	RecordedByAdminID  ids.AdminID
	RepliedByAccountID ids.AccountID

	Evidence []Evidence
}

type InquiryWithdrawal struct {
	At      time.Time
	AdminID ids.AdminID
	Cause   InquiryWithdrawCause
}

func (i CaseInquiry) Open() bool { return i.Reply == nil && i.Withdrawn == nil }

func (i CaseInquiry) State() InquiryState {
	switch {
	case i.Reply != nil:
		return InquiryStateReplied
	case i.Withdrawn != nil:
		return InquiryStateWithdrawn
	}
	return InquiryStateOpen
}

type InquiryBlock string

const (
	InquiryBlockWithdrawn InquiryBlock = "WITHDRAWN"

	InquiryBlockReplied InquiryBlock = "REPLIED"
)

func InquiryBlockValues() []InquiryBlock {
	return []InquiryBlock{InquiryBlockWithdrawn, InquiryBlockReplied}
}

func (b InquiryBlock) Text() uitext.Message {
	switch b {
	case InquiryBlockWithdrawn:
		return text.InquiryUnavailableWithdrawn()
	case InquiryBlockReplied:
		return text.InquiryUnavailableReplied()
	}
	return uitext.Message{}
}

type InquiryAvailability struct {
	RecordReply, Withdraw []InquiryBlock
}

func (i CaseInquiry) Availability() InquiryAvailability {
	var a InquiryAvailability
	switch i.State() {
	case InquiryStateOpen:
	case InquiryStateWithdrawn:
		a.RecordReply = []InquiryBlock{InquiryBlockWithdrawn}
		a.Withdraw = []InquiryBlock{InquiryBlockWithdrawn}
	case InquiryStateReplied:
		a.RecordReply = []InquiryBlock{InquiryBlockReplied}
		a.Withdraw = []InquiryBlock{InquiryBlockReplied}
	}
	return a
}

type SellerInquiry struct {
	CaseInquiry
	CanReply        bool
	AttachmentCount int
}

type AccountInquiryListInput struct {
	AccountID ids.AccountID
	PageSize  int32
	State     *InquiryState
	After     *InquiryCursor
}

type SellerInquiryPage struct {
	Items             []SellerInquiry
	Next              *InquiryCursor
	PendingReplyCount int32
}

type ReplyToInquiryInput struct {
	AccountID      ids.AccountID
	InquiryID      ids.CaseInquiryID
	Body           string
	EvidenceTokens []string
}

type AdminInquiry struct {
	CaseInquiry
	Availability InquiryAvailability
}

type CreateCaseInquiryInput struct {
	CaseID    ids.CaseID
	AdminID   ids.AdminID
	Action    string
	Kind      InquiryKind
	Message   string
	DueAt     *time.Time
	RequestID *uuid.UUID
}

type RecordCaseInquiryReplyInput struct {
	InquiryID      ids.CaseInquiryID
	AdminID        ids.AdminID
	Action         string
	Channel        InquiryReplyChannel
	ReceivedAt     time.Time
	Body           string
	EvidenceTokens []string
}

type WithdrawCaseInquiryInput struct {
	InquiryID ids.CaseInquiryID
	AdminID   ids.AdminID
	Action    string
}

type InquiryCursor struct {
	CreatedAt time.Time
	ID        ids.CaseInquiryID
}

func (c InquiryCursor) Valid() bool { return !c.ID.IsZero() && !c.CreatedAt.IsZero() }

type CaseInquiryListInput struct {
	CaseID   ids.CaseID
	PageSize int32
	After    *InquiryCursor
}

type AdminInquiryPage struct {
	Items []AdminInquiry
	Next  *InquiryCursor
}
