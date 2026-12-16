package handler

import (
	"regexp"
	"strconv"

	"github.com/Will413028/hawkr/gateway/internal/response"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pkglogger "github.com/Will413028/hawkr/go-pkg/logger"
	accountpb "github.com/Will413028/hawkr/go-pkg/proto/account"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	grpcstatus "google.golang.org/grpc/status"
)

const (
	HeaderOperationCredential = "X-HK-Operation-Session"
	headerIdempotencyKey      = "Idempotency-Key"
)

var (
	delegationHandoffCodeRE = regexp.MustCompile(`^dhof_[A-Za-z0-9_-]{43}$`)
)

type DelegationTargetData struct {
	StoreID string `json:"storeId"`

	SellerAccountID string `json:"sellerAccountId"`
	StoreName       string `json:"storeName"`
}

type DelegationActorData struct {
	AdminID     string `json:"adminId"`
	DisplayName string `json:"displayName"`
}

type DelegationReasonData struct {
	Code                  string `json:"code"`
	Label                 string `json:"label"`
	CaseReferenceRequired bool   `json:"caseReferenceRequired"`
}

type DelegationSessionData struct {
	SessionID   string               `json:"sessionId"`
	DisplayCode string               `json:"displayCode"`
	Target      DelegationTargetData `json:"target"`
	Actor       DelegationActorData  `json:"actor"`
	Reason      DelegationReasonData `json:"reason"`

	CaseReference string   `json:"caseReference"`
	Capabilities  []string `json:"capabilities"`
	IssuedAt      string   `json:"issuedAt"`
	ExpiresAt     string   `json:"expiresAt"`

	Status string `json:"status"`

	Revision int64 `json:"revision"`
}

type DelegationEndData struct {
	Ended bool `json:"ended"`
}

type DelegationRedeemData struct {
	OperationCredential string                `json:"operationCredential"`
	Session             DelegationSessionData `json:"session"`
}

type RedeemDelegationHandoffRequest struct {
	HandoffCode string `json:"handoffCode"`
}

func delegationLocalMessage(code int32) string {
	switch code {
	case bizcode.DelegationInvalidCommand:
		return "代行請求參數不正確"
	case bizcode.DelegationAdminSessionRequired:
		return "管理員登入已失效，請重新登入"
	case bizcode.DelegationCredentialInvalid:
		return "代行憑證無效，請重新建立工作階段"
	case bizcode.DelegationSessionNotFound:
		return "找不到指定的代行工作階段"
	case bizcode.DelegationHandoffInvalid:
		return "此代行連結已失效，請回管理後台重新開始"
	case bizcode.DelegationUpstreamUnavailable:
		return "代行營運服務暫時無法使用，請稍後再試"
	default:
		return "代行請求遭拒"
	}
}

func delegationDeny(c *gin.Context, code int32, detail string) {
	msg := detail
	if msg == "" {
		msg = delegationLocalMessage(code)
	}
	response.BizStatus(c, code, msg)
}

func delegationUpstreamDeny(c *gin.Context, code int32, msg string) {
	if msg == "" {
		msg = delegationLocalMessage(code)
	}
	response.BizStatus(c, code, msg)
}

var delegationBizPrefixRE = regexp.MustCompile(`^\[(\d+)\]\s*(.*)$`)

func delegationGrpcFailure(c *gin.Context, event string, err error) {
	if st, ok := grpcstatus.FromError(err); ok {
		if m := delegationBizPrefixRE.FindStringSubmatch(st.Message()); m != nil {
			if code, convErr := strconv.ParseInt(m[1], 10, 32); convErr == nil && code > 0 {
				response.BizStatus(c, int32(code), m[2])
				return
			}
		}
	}
	delegationUpstreamFailure(c, event, err)
}

func delegationUpstreamFailure(c *gin.Context, event string, err error) {
	if err != nil {
		pkglogger.Info(c.Request.Context(), event, zap.Error(err))
	} else {
		pkglogger.Info(c.Request.Context(), event)
	}
	response.BizStatus(c, bizcode.DelegationUpstreamUnavailable,
		delegationLocalMessage(bizcode.DelegationUpstreamUnavailable))
}

func delegationCredential(c *gin.Context) string {
	v := c.GetHeader(HeaderOperationCredential)
	c.Request.Header.Del(HeaderOperationCredential)
	return v
}

func toDelegationSessionData(s *accountpb.OperationSessionSummary) DelegationSessionData {
	caps := s.GetCapabilities()
	if caps == nil {
		caps = []string{}
	}
	out := DelegationSessionData{
		SessionID:   s.GetSessionId(),
		DisplayCode: s.GetDisplayCode(),
		Target: DelegationTargetData{
			StoreID:         s.GetTarget().GetStoreId(),
			SellerAccountID: s.GetTarget().GetSellerAccountId(),
			StoreName:       s.GetTarget().GetStoreName(),
		},
		Actor: DelegationActorData{
			AdminID:     s.GetActor().GetAdminId(),
			DisplayName: s.GetActor().GetDisplayName(),
		},
		Reason: DelegationReasonData{
			Code:                  s.GetReason().GetCode(),
			Label:                 s.GetReason().GetLabel(),
			CaseReferenceRequired: s.GetReason().GetCaseReferenceRequired(),
		},
		Capabilities: caps,
		IssuedAt:     s.GetIssuedAt(),
		ExpiresAt:    s.GetExpiresAt(),
		Status:       s.GetStatus(),
		Revision:     s.GetRevision(),
	}
	out.CaseReference = s.GetCaseReference()
	return out
}

// @Summary      查詢當前代行工作階段
// @Description  由 operation credential 反查工作階段摘要，含終態（status 為 active／expired／revoked 三值之一，hard 到期與閒置逾時共用 expired）。完全唯讀：不 bump revision、不延長 expiresAt、不順延 last_active_at——工作區每 30 秒輪詢一次，把輪詢算成活動閒置逾時就永遠不會觸發。無 query、無 body：目標店家只能由工作階段快照決定。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Param        X-HK-Operation-Session  header  string  true  "operation credential"
// @Success      200  {object}  object{code=int,message=string,data=handler.DelegationSessionData}
// @Failure      401  {object}  object{code=int,message=string,traceId=string}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/delegated-operations/current [get]
func (h *Holder) GetCurrentDelegatedOperation(c *gin.Context) {
	credential := delegationCredential(c)
	if credential == "" {
		delegationDeny(c, bizcode.DelegationCredentialInvalid, "")
		return
	}

	resp, err := h.Account.GetCurrentDelegationSession(c.Request.Context(), credential, false,
		h.Delegation.GrpcDeadlineCurrentMs)
	if err != nil {
		delegationGrpcFailure(c, "查詢代行工作階段失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}
	data := resp.GetData()
	if data == nil {
		delegationDeny(c, bizcode.DelegationCredentialInvalid, "")
		return
	}

	response.OK(c, toDelegationSessionData(data))
}

// @Summary      結束當前代行工作階段
// @Description  結束＝立刻到期（expires_at 收到 now），語意與 expired 一致，不需要任何排程器。冪等：已結束／已到期／已撤銷仍回同樣的 200；credential 無法解析時同樣回 200 {"ended":true}——此時不存在任何以該 credential 進行的代行，而回 401／404 會讓前端判定「結果不明」並把工作區寫入永久封鎖。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Param        X-HK-Operation-Session  header  string  false  "operation credential"
// @Success      200  {object}  object{code=int,message=string,data=handler.DelegationEndData}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/delegated-operations/current [delete]
func (h *Holder) EndCurrentDelegatedOperation(c *gin.Context) {
	credential := delegationCredential(c)
	if credential == "" {
		response.OK(c, DelegationEndData{Ended: true})
		return
	}

	resp, err := h.Account.EndDelegationSession(c.Request.Context(), credential, c.GetString("request_id"),
		h.Delegation.GrpcDeadlineCreateMs)
	if err != nil {
		delegationUpstreamFailure(c, "結束代行工作階段失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamFailure(c, "結束代行工作階段回應非零業務碼", nil)
		return
	}

	response.OK(c, DelegationEndData{Ended: true})
}

// @Summary      兌換代行交接碼
// @Description  ADM 與代行工作區在兩個不同 host，兩邊的憑證都是 host-only cookie 彼此讀不到，因此跨 host 傳遞的是一把單次、60 秒、與工作階段綁定的兌換碼，credential 本身從不離開伺服器之間的連線。本端點不要 ADM session、也不要 operation credential，授權完全由 code 自己的四道防護承擔。失敗一律 9282／410：不存在、已兌換、逾時、工作階段已不可用四種成因刻意共用同一個碼——分開等於送給攻擊者一支「這把 code 存在嗎」的探測器。
// @Tags         代行營運 (Delegated Operations)
// @Accept       json
// @Produce      json
// @Param        request  body  handler.RedeemDelegationHandoffRequest  true  "handoff code"
// @Success      200  {object}  object{code=int,message=string,data=handler.DelegationRedeemData}
// @Failure      410  {object}  object{code=int,message=string,traceId=string}
// @Failure      424  {object}  object{code=int,message=string,traceId=string}
// @Router       /admin/delegated-operations/handoff/redeem [post]
func (h *Holder) RedeemDelegationHandoff(c *gin.Context) {
	var req RedeemDelegationHandoffRequest
	if err := c.ShouldBindJSON(&req); err != nil || !delegationHandoffCodeRE.MatchString(req.HandoffCode) {
		delegationDeny(c, bizcode.DelegationHandoffInvalid, "")
		return
	}

	resp, err := h.Account.RedeemDelegationHandoff(c.Request.Context(), req.HandoffCode,
		c.GetString("request_id"), h.Delegation.GrpcDeadlineCreateMs)
	if err != nil {
		delegationGrpcFailure(c, "兌換代行交接碼失敗", err)
		return
	}
	if resp.GetCode() != 0 {
		delegationUpstreamDeny(c, resp.GetCode(), resp.GetMessage())
		return
	}
	data := resp.GetData()
	if data == nil || data.GetOperationCredential() == "" || data.GetSession() == nil {
		delegationUpstreamFailure(c, "兌換代行交接碼回應不完整", nil)
		return
	}

	response.OK(c, DelegationRedeemData{
		OperationCredential: data.GetOperationCredential(),
		Session:             toDelegationSessionData(data.GetSession()),
	})
}
