package fsm

import "github.com/Will413028/hawkr/go-pkg/codemeta"

type DocumentTransition struct {
	From    []string
	To      string
	Trigger string
}

var (
	docPending              = codemeta.InvoiceDocumentStatusPending.Value
	docIssuing              = codemeta.InvoiceDocumentStatusIssuing.Value
	docIssued               = codemeta.InvoiceDocumentStatusIssued.Value
	docIssueFailed          = codemeta.InvoiceDocumentStatusIssueFailed.Value
	docAwaitingManual       = codemeta.InvoiceDocumentStatusAwaitingManual.Value
	docVoiding              = codemeta.InvoiceDocumentStatusVoiding.Value
	docVoided               = codemeta.InvoiceDocumentStatusVoided.Value
	docSuperseded           = codemeta.InvoiceDocumentStatusSuperseded.Value
	docCancelledBeforeIssue = codemeta.InvoiceDocumentStatusCancelledBeforeIssue.Value
	docNotApplicable        = codemeta.InvoiceDocumentStatusNotApplicable.Value
	docResolvedExternally   = codemeta.InvoiceDocumentStatusResolvedExternally.Value
)

var DocumentTransitions = []DocumentTransition{
	{From: nil, To: docPending, Trigger: "order.paid 消費 / ADM 手動建單（AMEGO_AUTO 或 PLATFORM_RECEIPT）"},
	{From: nil, To: docNotApplicable, Trigger: "決策樹判定不由平台開立，或 ZERO_AMOUNT"},
	{From: []string{docPending}, To: docIssuing, Trigger: "ISSUE operation READY→SENDING"},
	{From: []string{docPending}, To: docCancelledBeforeIssue, Trigger: "累計退款 = 實付總額"},
	{From: []string{docIssuing}, To: docIssued, Trigger: "f0401 code=0 或 invoice_query 回填"},
	{From: []string{docIssuing}, To: docIssueFailed, Trigger: "operation 進入 FAILED_PERMANENT / FAILED_RETRY_EXHAUSTED / FAILED_UNKNOWN / SELLER_ACTION_REQUIRED"},
	{From: []string{docIssuing}, To: docPending, Trigger: "operation 退回 RETRY_SCHEDULED"},
	{From: []string{docIssueFailed}, To: docIssuing, Trigger: "ADM 重試 / worker 重試（operation 已回 READY）"},
	{From: []string{docPending, docIssueFailed}, To: docAwaitingManual, Trigger: "fail-closed 偵測命中，或 ADM 判定需人工（必填 manual_reason_code）"},
	{From: []string{docAwaitingManual}, To: docPending, Trigger: "ADM 給出判定（funding_decision 等），回自動線"},
	{From: []string{docAwaitingManual}, To: docResolvedExternally, Trigger: "賣家回報自行開立號碼"},
	{From: []string{docAwaitingManual}, To: docCancelledBeforeIssue, Trigger: "ADM 雙人確認本單不需開立"},
	{From: []string{docIssueFailed}, To: docResolvedExternally, Trigger: "賣家回報自行開立號碼（operation 在 MANUAL_PROCESS_ALLOWED）"},
	{From: []string{docIssued}, To: docVoiding, Trigger: "VOID operation READY→SENDING"},
	{From: []string{docVoiding}, To: docVoided, Trigger: "invoice_query 確認 invoice_type = C0501"},
	{From: []string{docVoiding}, To: docIssued, Trigger: "f0501 回 3050121/3050123/3050126/3050141"},
	{From: []string{docVoided, docIssued}, To: docSuperseded, Trigger: "重開文件已 ISSUED"},
}

var DocumentTerminalStates = []string{
	docCancelledBeforeIssue,
	docNotApplicable,
	docResolvedExternally,
	docSuperseded,
	docVoided,
}

func DocumentAllowedFrom(to string) ([]string, bool) {
	seen := map[string]struct{}{}
	out := []string{}
	found := false
	for _, t := range DocumentTransitions {
		if t.To != to {
			continue
		}
		found = true
		for _, f := range t.From {
			if _, dup := seen[f]; dup {
				continue
			}
			seen[f] = struct{}{}
			out = append(out, f)
		}
	}
	return out, found
}

func CanTransitionDocument(from, to string) bool {
	for _, t := range DocumentTransitions {
		if t.To != to {
			continue
		}
		for _, f := range t.From {
			if f == from {
				return true
			}
		}
	}
	return false
}

func IsDocumentTerminal(status string) bool {
	for _, s := range DocumentTerminalStates {
		if s == status {
			return true
		}
	}
	return false
}
