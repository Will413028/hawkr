package amego

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	gobreaker "github.com/sony/gobreaker/v2"
	"google.golang.org/api/idtoken"
)

type Credential struct {
	IssuerID int64
	Invoice  string
	AppKey   string
}

func (c Credential) String() string {
	return fmt.Sprintf("amego.Credential{IssuerID:%d, Invoice:%s, AppKey:<redacted>}", c.IssuerID, c.Invoice)
}

type Client interface {
	IssueInvoice(ctx context.Context, c Credential, req IssueRequest) (*IssueResult, error)
	VoidInvoice(ctx context.Context, c Credential, req VoidRequest) (*VoidAccepted, error)
	IssueAllowance(ctx context.Context, c Credential, req AllowanceRequest) (*AllowanceResult, error)
	VoidAllowance(ctx context.Context, c Credential, req VoidAllowanceRequest) (*VoidAccepted, error)

	QueryInvoiceByOrderID(ctx context.Context, c Credential, orderID string) (*InvoiceDetail, error)
	QueryInvoiceByNumber(ctx context.Context, c Credential, number string) (*InvoiceDetail, error)
	ListInvoices(ctx context.Context, c Credential, req ListRequest) (*InvoicePage, error)
	QueryAllowance(ctx context.Context, c Credential, allowanceNumber string) (*AllowanceDetail, error)
	FetchInvoiceFileURL(ctx context.Context, c Credential, req FileRequest) (string, error)

	VerifyMobileBarcode(ctx context.Context, c Credential, barcode string) error
	QueryCompanyNames(ctx context.Context, c Credential, bans []string) (map[string]string, error)

	ListTracks(ctx context.Context, c Credential, year, period int) ([]Track, error)
	TrackStatus(ctx context.Context, c Credential, year, period int, trackAPICode string) ([]TrackBalance, error)
	ServerTime(ctx context.Context) (time.Time, error)

	InvoiceUploadStatus(ctx context.Context, c Credential, number string) (*UploadStatus, error)
	AllowanceUploadStatus(ctx context.Context, c Credential, allowanceNumber string) (*UploadStatus, error)
}

type Deadlines struct {
	Issue time.Duration
	Query time.Duration
	List  time.Duration
	Time  time.Duration
}

func DefaultDeadlines() Deadlines {
	return Deadlines{Issue: 30 * time.Second, Query: 10 * time.Second, List: 20 * time.Second, Time: 5 * time.Second}
}

type BreakerSettings struct {
	MaxRequests uint32
	Interval    time.Duration
	Timeout     time.Duration
	Failures    uint32
}

func DefaultBreakerSettings() BreakerSettings {
	return BreakerSettings{MaxRequests: 3, Interval: 30 * time.Second, Timeout: 10 * time.Second, Failures: 5}
}

type Options struct {
	BaseURL    string
	HTTPClient *http.Client
	Clock      *Clock
	Audit      AuditSink

	AllowRealInvoice bool

	TestInvoice string

	RateLimitQPS int
	Breaker      BreakerSettings
	Deadlines    Deadlines

	now func() time.Time
}

type HTTPClient struct {
	baseURL string
	http    *http.Client
	clock   *Clock
	limiter *rateLimiter
	breaker *gobreaker.CircuitBreaker[[]byte]

	perIssuerMu sync.Mutex
	perIssuer   map[int64]*gobreaker.CircuitBreaker[[]byte]
	breakerSet  BreakerSettings
	audit       AuditSink
	deadlines   Deadlines

	allowRealInvoice bool
	testInvoice      string
	now              func() time.Time
}

var _ Client = (*HTTPClient)(nil)

func NewTransport(ctx context.Context, baseURL, proxyCallerKeyFile string, backstop time.Duration) (*http.Client, error) {
	var hc *http.Client
	if proxyCallerKeyFile == "" {
		hc = &http.Client{}
	} else {
		var err error
		hc, err = idtoken.NewClient(ctx, baseURL, idtoken.WithAuthCredentialsFile(idtoken.ServiceAccount, proxyCallerKeyFile))
		if err != nil {
			return nil, fmt.Errorf("amego idtoken client: %w", err)
		}
	}
	hc.Timeout = backstop
	return hc, nil
}

func New(opts Options) (*HTTPClient, error) {
	if opts.BaseURL == "" {
		return nil, errors.New("amego: BaseURL is required")
	}
	if opts.TestInvoice == "" {
		return nil, errors.New("amego: TestInvoice is required (AMEGO_TEST_INVOICE)")
	}
	nowFn := opts.now
	if nowFn == nil {
		nowFn = time.Now
	}
	clk := opts.Clock
	if clk == nil {
		clk = newClockWithSource(nowFn)
	}
	sink := opts.Audit
	if sink == nil {
		sink = NoopAuditSink{}
	}
	dl := opts.Deadlines
	if dl.Issue == 0 || dl.Query == 0 || dl.List == 0 || dl.Time == 0 {
		return nil, errors.New("amego: all four deadlines must be set (§4.5.12)")
	}
	bs := opts.Breaker
	if bs.Failures == 0 {
		bs = DefaultBreakerSettings()
	}
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: dl.Issue + 5*time.Second}
	}
	cb := gobreaker.NewCircuitBreaker[[]byte](gobreaker.Settings{
		Name:        "amego-global",
		MaxRequests: bs.MaxRequests,
		Interval:    globalBreakerWindow,
		Timeout:     bs.Timeout,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			if counts.Requests < globalBreakerMinSamples {
				return false
			}
			return float64(counts.TotalFailures)/float64(counts.Requests) >= globalBreakerFailureRatio
		},
		IsExcluded: func(err error) bool {
			if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
				return true
			}
			return isExcludedFromBreaker(err)
		},
	})
	return &HTTPClient{
		baseURL:          strings.TrimRight(opts.BaseURL, "/"),
		http:             hc,
		clock:            clk,
		limiter:          newRateLimiter(opts.RateLimitQPS, nowFn),
		breaker:          cb,
		perIssuer:        make(map[int64]*gobreaker.CircuitBreaker[[]byte]),
		breakerSet:       bs,
		audit:            sink,
		deadlines:        dl,
		allowRealInvoice: opts.AllowRealInvoice,
		testInvoice:      opts.TestInvoice,
		now:              nowFn,
	}, nil
}

func (c *HTTPClient) Clock() *Clock { return c.clock }

func (c *HTTPClient) BreakerOpen() bool { return c.breaker.State() == gobreaker.StateOpen }

func (c *HTTPClient) BreakerOpenFor(issuerID int64) bool {
	return c.breakerFor(issuerID).State() == gobreaker.StateOpen
}

func (c *HTTPClient) guardEnvironment(cred Credential) *APIError {
	if c.allowRealInvoice {
		return nil
	}
	if c.testInvoice != "" && cred.Invoice == c.testInvoice {
		return nil
	}
	return &APIError{
		Code:  CodeEnvGuard,
		Class: ClassManual,
		Msg: fmt.Sprintf(
			"AMEGO_ALLOW_REAL_INVOICE=false 且賣家統編 %s 不是 AMEGO_TEST_INVOICE(%s)："+
				"拒絕外呼，避免對真實公司開出無法回收的真發票",
			cred.Invoice, c.testInvoice),
		KnownCode: true,
	}
}

func (c *HTTPClient) do(ctx context.Context, cred Credential, endpoint string, payload any, deadline time.Duration) (raw []byte, retErr error) {
	if gerr := c.guardEnvironment(cred); gerr != nil {
		gerr.Endpoint = endpoint
		return nil, gerr
	}

	dataJSON, err := encodeOnce(payload)
	if err != nil {
		return nil, &APIError{Endpoint: endpoint, Code: "ENCODE", Class: ClassPermanent, Kind: ErrorKindDecode, Msg: err.Error(), KnownCode: true, wrapped: err}
	}
	unixSec := c.clock.Unix()
	sign := signature(dataJSON, unixSec, cred.AppKey)
	form := buildForm(cred.Invoice, dataJSON, unixSec, sign)

	opID, attempt := auditFromContext(ctx)
	ctx = ensureCorrelationID(ctx)
	started := c.now()
	ex := Exchange{
		Endpoint:    endpoint,
		IssuerID:    cred.IssuerID,
		OperationID: opID,
		AttemptSeq:  attempt,
		RequestMasked: map[string]string{
			"data": dataJSON,
			"time": strconv.FormatInt(unixSec, 10),
			"sign": maskSign(sign),
		},
		OccurredAt: started,
	}
	defer func() {
		elapsed := c.now().Sub(started)
		ex.LatencyMS = elapsed.Milliseconds()
		var apiErr *APIError
		if errors.As(retErr, &apiErr) {
			ex.ProviderCode = apiErr.Code
			ex.ProviderMessage = apiErr.Msg
			ex.ErrorKind = apiErr.Kind
			if apiErr.HTTPStatus != 0 {
				ex.HTTPStatus = apiErr.HTTPStatus
			}
		}
		observeCall(endpoint, apiErr, elapsed.Seconds())
		safeRecord(ctx, c.audit, ex)
	}()

	callCtx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()

	if werr := c.limiter.Wait(callCtx); werr != nil {
		observeLocalRateLimited()
		return nil, &APIError{Endpoint: endpoint, Code: "RATE_LIMIT_LOCAL", Class: ClassRetryable, Kind: ErrorKindConn, Msg: werr.Error(), KnownCode: true, wrapped: werr}
	}

	perStore := c.breakerFor(cred.IssuerID)
	body, berr := c.breaker.Execute(func() ([]byte, error) {
		return perStore.Execute(func() ([]byte, error) {
			return c.roundTrip(callCtx, endpoint, form, &ex)
		})
	})
	if berr != nil {
		if open := asOpenStateError(endpoint, berr); open != nil {
			return nil, open
		}
		return nil, berr
	}
	return body, nil
}

func (c *HTTPClient) roundTrip(ctx context.Context, endpoint string, form url.Values, ex *Exchange) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, &APIError{Endpoint: endpoint, Code: "REQUEST", Class: ClassReconcile, Kind: ErrorKindConn, Msg: err.Error(), KnownCode: true, wrapped: err}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.http.Do(req)
	if err != nil {
		kind := ErrorKindConn
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			kind = ErrorKindTimeout
		}
		return nil, &APIError{Endpoint: endpoint, Code: "TRANSPORT", Class: ClassReconcile, Kind: kind, Msg: err.Error(), KnownCode: true, wrapped: err}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &APIError{Endpoint: endpoint, Code: "TRANSPORT", Class: ClassReconcile, Kind: ErrorKindConn, HTTPStatus: resp.StatusCode, Msg: err.Error(), KnownCode: true, wrapped: err}
	}
	ex.HTTPStatus = resp.StatusCode
	ex.ResponseMasked = string(raw)

	if resp.StatusCode != http.StatusOK {
		return nil, &APIError{Endpoint: endpoint, Code: "HTTP_" + strconv.Itoa(resp.StatusCode), Class: ClassReconcile, Kind: ErrorKindConn, HTTPStatus: resp.StatusCode, Msg: string(raw), KnownCode: false}
	}

	var head struct {
		Code providerCode `json:"code"`
		Msg  string       `json:"msg"`
	}
	if uerr := json.Unmarshal(raw, &head); uerr != nil {
		return nil, &APIError{Endpoint: endpoint, Code: ErrorKindDecode, Class: ClassPermanent, Kind: ErrorKindDecode, HTTPStatus: resp.StatusCode, Msg: truncateForLog(string(raw)), KnownCode: true, wrapped: uerr}
	}
	code := string(head.Code)
	if code != "0" {
		apiErr := newProviderError(endpoint, code, head.Msg, resp.StatusCode)
		if code == "21" {
			c.limiter.Degrade()
		}
		return nil, apiErr
	}
	return raw, nil
}

func truncateForLog(s string) string {
	const max = 512
	if len(s) <= max {
		return s
	}
	return s[:max] + "…(truncated)"
}

func (c *HTTPClient) IssueInvoice(ctx context.Context, cred Credential, req IssueRequest) (*IssueResult, error) {
	raw, err := c.do(ctx, cred, EndpointIssue, req, c.deadlines.Issue)
	if err != nil {
		return nil, err
	}
	var env issueEnvelope
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		return nil, decodeErr(EndpointIssue, uerr)
	}
	return &IssueResult{
		InvoiceNumber: env.InvoiceNumber,
		InvoiceTime:   env.InvoiceTime,
		RandomNumber:  env.RandomNumber,
		Barcode:       env.Barcode,
		QRCodeLeft:    env.QRCodeLeft,
		QRCodeRight:   env.QRCodeRight,
	}, nil
}

func (c *HTTPClient) VoidInvoice(ctx context.Context, cred Credential, req VoidRequest) (*VoidAccepted, error) {
	if _, err := c.do(ctx, cred, EndpointVoid, []VoidRequest{req}, c.deadlines.Issue); err != nil {
		return nil, err
	}
	return &VoidAccepted{Accepted: true}, nil
}

func (c *HTTPClient) IssueAllowance(ctx context.Context, cred Credential, req AllowanceRequest) (*AllowanceResult, error) {
	if _, err := c.do(ctx, cred, EndpointAllowance, []AllowanceRequest{req}, c.deadlines.Issue); err != nil {
		return nil, err
	}
	return &AllowanceResult{AllowanceNumber: req.AllowanceNumber, Accepted: true}, nil
}

func (c *HTTPClient) VoidAllowance(ctx context.Context, cred Credential, req VoidAllowanceRequest) (*VoidAccepted, error) {
	if _, err := c.do(ctx, cred, EndpointVoidAllowance, []VoidAllowanceRequest{req}, c.deadlines.Issue); err != nil {
		return nil, err
	}
	return &VoidAccepted{Accepted: true}, nil
}

type invoiceQueryRequest struct {
	Type          string `json:"type"`
	OrderID       string `json:"order_id,omitempty"`
	InvoiceNumber string `json:"invoice_number,omitempty"`
}

func (c *HTTPClient) QueryInvoiceByOrderID(ctx context.Context, cred Credential, orderID string) (*InvoiceDetail, error) {
	return c.queryInvoice(ctx, cred, invoiceQueryRequest{Type: "order", OrderID: orderID})
}

func (c *HTTPClient) QueryInvoiceByNumber(ctx context.Context, cred Credential, number string) (*InvoiceDetail, error) {
	return c.queryInvoice(ctx, cred, invoiceQueryRequest{Type: "invoice", InvoiceNumber: number})
}

func (c *HTTPClient) queryInvoice(ctx context.Context, cred Credential, req invoiceQueryRequest) (*InvoiceDetail, error) {
	raw, err := c.do(ctx, cred, EndpointInvoiceQuery, req, c.deadlines.Query)
	if err != nil {
		return nil, err
	}
	var env stdEnvelope
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		return nil, decodeErr(EndpointInvoiceQuery, uerr)
	}
	var detail InvoiceDetail
	if len(env.Data) > 0 {
		if uerr := json.Unmarshal(env.Data, &detail); uerr != nil {
			return nil, decodeErr(EndpointInvoiceQuery, uerr)
		}
	}
	return &detail, nil
}

func (c *HTTPClient) ListInvoices(ctx context.Context, cred Credential, req ListRequest) (*InvoicePage, error) {
	raw, err := c.do(ctx, cred, EndpointInvoiceList, req, c.deadlines.List)
	if err != nil {
		return nil, err
	}
	var env pageEnvelope
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		return nil, decodeErr(EndpointInvoiceList, uerr)
	}
	page := &InvoicePage{PageTotal: env.PageTotal, PageNow: env.PageNow, DataTotal: env.DataTotal}
	if len(env.Data) > 0 {
		if uerr := json.Unmarshal(env.Data, &page.Records); uerr != nil {
			return nil, decodeErr(EndpointInvoiceList, uerr)
		}
	}
	return page, nil
}

func (c *HTTPClient) QueryAllowance(ctx context.Context, cred Credential, allowanceNumber string) (*AllowanceDetail, error) {
	payload := struct {
		AllowanceNumber string `json:"allowance_number"`
	}{AllowanceNumber: allowanceNumber}
	raw, err := c.do(ctx, cred, EndpointAllowanceQuery, payload, c.deadlines.Query)
	if err != nil {
		return nil, err
	}
	var env stdEnvelope
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		return nil, decodeErr(EndpointAllowanceQuery, uerr)
	}
	var detail AllowanceDetail
	if len(env.Data) > 0 {
		if uerr := json.Unmarshal(env.Data, &detail); uerr != nil {
			return nil, decodeErr(EndpointAllowanceQuery, uerr)
		}
	}
	return &detail, nil
}

var validDownloadStyles = map[int]bool{0: true, 1: true, 2: true, 3: true, 5: true}

func (c *HTTPClient) FetchInvoiceFileURL(ctx context.Context, cred Credential, req FileRequest) (string, error) {
	if !validDownloadStyles[req.DownloadStyle] {
		return "", &APIError{
			Endpoint: EndpointInvoiceFile, Code: "DOWNLOAD_STYLE", Class: ClassPermanent,
			Msg: fmt.Sprintf("download_style=%d 不在白名單 {0,1,2,3,5}", req.DownloadStyle), KnownCode: true,
		}
	}
	raw, err := c.do(ctx, cred, EndpointInvoiceFile, req, c.deadlines.Query)
	if err != nil {
		return "", err
	}
	var env stdEnvelope
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		return "", decodeErr(EndpointInvoiceFile, uerr)
	}
	var data struct {
		FileURL string `json:"file_url"`
	}
	if len(env.Data) > 0 {
		if uerr := json.Unmarshal(env.Data, &data); uerr != nil {
			return "", decodeErr(EndpointInvoiceFile, uerr)
		}
	}
	return data.FileURL, nil
}

func (c *HTTPClient) VerifyMobileBarcode(ctx context.Context, cred Credential, barcode string) error {
	payload := struct {
		BarCode string `json:"barCode"`
	}{BarCode: barcode}
	_, err := c.do(ctx, cred, EndpointBarcode, payload, c.deadlines.Query)
	return err
}

func (c *HTTPClient) QueryCompanyNames(ctx context.Context, cred Credential, bans []string) (map[string]string, error) {
	payload := make([]struct {
		Ban string `json:"ban"`
	}, 0, len(bans))
	for _, b := range bans {
		payload = append(payload, struct {
			Ban string `json:"ban"`
		}{Ban: b})
	}
	raw, err := c.do(ctx, cred, EndpointBanQuery, payload, c.deadlines.Query)
	if err != nil {
		return nil, err
	}
	var env stdEnvelope
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		return nil, decodeErr(EndpointBanQuery, uerr)
	}
	var rows []struct {
		Ban  string `json:"ban"`
		Name string `json:"name"`
	}
	if len(env.Data) > 0 {
		if uerr := json.Unmarshal(env.Data, &rows); uerr != nil {
			return nil, decodeErr(EndpointBanQuery, uerr)
		}
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Ban] = r.Name
	}
	return out, nil
}

type trackRequest struct {
	Year         int    `json:"Year"`
	Period       int    `json:"Period"`
	TrackAPICode string `json:"TrackApiCode,omitempty"`
}

func (c *HTTPClient) ListTracks(ctx context.Context, cred Credential, year, period int) ([]Track, error) {
	raw, err := c.do(ctx, cred, EndpointTrackAll, trackRequest{Year: year, Period: period}, c.deadlines.Query)
	if err != nil {
		return nil, err
	}
	var env stdEnvelope
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		return nil, decodeErr(EndpointTrackAll, uerr)
	}
	var tracks []Track
	if len(env.Data) > 0 {
		if uerr := json.Unmarshal(env.Data, &tracks); uerr != nil {
			return nil, decodeErr(EndpointTrackAll, uerr)
		}
	}
	return tracks, nil
}

func (c *HTTPClient) TrackStatus(ctx context.Context, cred Credential, year, period int, trackAPICode string) ([]TrackBalance, error) {
	raw, err := c.do(ctx, cred, EndpointTrackStatus, trackRequest{Year: year, Period: period, TrackAPICode: trackAPICode}, c.deadlines.Query)
	if err != nil {
		return nil, err
	}
	var env stdEnvelope
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		return nil, decodeErr(EndpointTrackStatus, uerr)
	}
	var rows []TrackBalance
	if len(env.Data) > 0 {
		if uerr := json.Unmarshal(env.Data, &rows); uerr != nil {
			return nil, decodeErr(EndpointTrackStatus, uerr)
		}
	}
	return rows, nil
}

func (c *HTTPClient) ServerTime(ctx context.Context) (time.Time, error) {
	callCtx, cancel := context.WithTimeout(ctx, c.deadlines.Time)
	defer cancel()
	if werr := c.limiter.Wait(callCtx); werr != nil {
		return time.Time{}, &APIError{Endpoint: EndpointServerTime, Code: "RATE_LIMIT_LOCAL", Class: ClassRetryable, Kind: ErrorKindConn, Msg: werr.Error(), KnownCode: true, wrapped: werr}
	}
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, c.baseURL+EndpointServerTime, nil)
	if err != nil {
		return time.Time{}, &APIError{Endpoint: EndpointServerTime, Code: "REQUEST", Class: ClassReconcile, Kind: ErrorKindConn, Msg: err.Error(), wrapped: err}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return time.Time{}, &APIError{Endpoint: EndpointServerTime, Code: "TRANSPORT", Class: ClassReconcile, Kind: ErrorKindConn, Msg: err.Error(), wrapped: err}
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return time.Time{}, &APIError{Endpoint: EndpointServerTime, Code: "TRANSPORT", Class: ClassReconcile, Kind: ErrorKindConn, HTTPStatus: resp.StatusCode, Msg: err.Error(), wrapped: err}
	}
	var env timeEnvelope
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		return time.Time{}, decodeErr(EndpointServerTime, uerr)
	}
	if env.Timestamp == 0 {
		return time.Time{}, &APIError{Endpoint: EndpointServerTime, Code: ErrorKindDecode, Class: ClassPermanent, Kind: ErrorKindDecode, Msg: "timestamp 缺席", KnownCode: true}
	}
	return time.Unix(env.Timestamp, 0).UTC(), nil
}

func (c *HTTPClient) InvoiceUploadStatus(ctx context.Context, cred Credential, number string) (*UploadStatus, error) {
	payload := []struct {
		InvoiceNumber string `json:"InvoiceNumber"`
	}{{InvoiceNumber: number}}
	raw, err := c.do(ctx, cred, EndpointInvoiceStatus, payload, c.deadlines.Query)
	if err != nil {
		return nil, err
	}
	return decodeUploadStatus(EndpointInvoiceStatus, raw, "invoice_number", number)
}

func (c *HTTPClient) AllowanceUploadStatus(ctx context.Context, cred Credential, allowanceNumber string) (*UploadStatus, error) {
	payload := []struct {
		AllowanceNumber string `json:"AllowanceNumber"`
	}{{AllowanceNumber: allowanceNumber}}
	raw, err := c.do(ctx, cred, EndpointAllowanceStatus, payload, c.deadlines.Query)
	if err != nil {
		return nil, err
	}
	return decodeUploadStatus(EndpointAllowanceStatus, raw, "allowance_number", allowanceNumber)
}

func decodeUploadStatus(endpoint string, raw []byte, numberField, want string) (*UploadStatus, error) {
	var env stdEnvelope
	if uerr := json.Unmarshal(raw, &env); uerr != nil {
		return nil, decodeErr(endpoint, uerr)
	}
	type row struct {
		InvoiceNumber   string `json:"invoice_number"`
		AllowanceNumber string `json:"allowance_number"`
		Type            string `json:"type"`
		Status          int    `json:"status"`
		TotalAmount     int64  `json:"total_amount"`
		TaxAmount       int64  `json:"tax_amount"`
	}
	pick := func(r row, key string) *UploadStatus {
		number := r.InvoiceNumber
		if numberField == "allowance_number" {
			number = r.AllowanceNumber
		}
		if number == "" {
			number = key
		}
		return &UploadStatus{Number: number, Type: r.Type, Status: r.Status, TotalAmount: r.TotalAmount, TaxAmount: r.TaxAmount}
	}
	trimmed := strings.TrimSpace(string(env.Data))
	if trimmed == "" || trimmed == "null" {
		return nil, &APIError{Endpoint: endpoint, Code: ErrorKindDecode, Class: ClassPermanent, Kind: ErrorKindDecode, Msg: "data 缺席", KnownCode: true}
	}
	if trimmed[0] == '[' {
		var rows []row
		if uerr := json.Unmarshal(env.Data, &rows); uerr != nil {
			return nil, decodeErr(endpoint, uerr)
		}
		for _, r := range rows {
			if s := pick(r, want); s.Number == want {
				return s, nil
			}
		}
		if len(rows) == 1 {
			return pick(rows[0], want), nil
		}
		return nil, &APIError{Endpoint: endpoint, Code: ErrorKindDecode, Class: ClassPermanent, Kind: ErrorKindDecode, Msg: "回應不含查詢的單號 " + want, KnownCode: true}
	}
	var m map[string]row
	if uerr := json.Unmarshal(env.Data, &m); uerr != nil {
		return nil, decodeErr(endpoint, uerr)
	}
	r, ok := m[want]
	if !ok {
		return nil, &APIError{Endpoint: endpoint, Code: ErrorKindDecode, Class: ClassPermanent, Kind: ErrorKindDecode, Msg: "回應不含查詢的單號 " + want, KnownCode: true}
	}
	return pick(r, want), nil
}

func decodeErr(endpoint string, err error) *APIError {
	return &APIError{Endpoint: endpoint, Code: ErrorKindDecode, Class: ClassPermanent, Kind: ErrorKindDecode, Msg: err.Error(), KnownCode: true, wrapped: err}
}

const (
	globalBreakerWindow       = 60 * time.Second
	globalBreakerMinSamples   = 20
	globalBreakerFailureRatio = 0.5
)

func (c *HTTPClient) breakerFor(issuerID int64) *gobreaker.CircuitBreaker[[]byte] {
	c.perIssuerMu.Lock()
	defer c.perIssuerMu.Unlock()
	if b, ok := c.perIssuer[issuerID]; ok {
		return b
	}
	b := gobreaker.NewCircuitBreaker[[]byte](gobreaker.Settings{
		Name:        "amego-issuer",
		MaxRequests: c.breakerSet.MaxRequests,
		Interval:    c.breakerSet.Interval,
		Timeout:     c.breakerSet.Timeout,
		ReadyToTrip: func(counts gobreaker.Counts) bool {
			return counts.ConsecutiveFailures >= c.breakerSet.Failures
		},
		IsExcluded: isExcludedFromBreaker,
	})
	c.perIssuer[issuerID] = b
	return b
}
