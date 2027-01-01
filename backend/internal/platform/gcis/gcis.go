package gcis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const DefaultBaseURL = "https://data.gcis.nat.gov.tw"

const DefaultTimeout = 5 * time.Second

const maxResponse = 1 << 20

const (
	companyOid  = "5F64D864-61CB-4D0D-8AD9-492047CC1EA6"
	businessOid = "426D5542-5F05-43EB-83F9-F1300F14E1F1"
)

var ErrUnavailable = errors.New("gcis：商業登記資料來源暫時無法使用")

var ErrInvalidTaxID = errors.New("gcis：統一編號必須是 8 碼數字")

type Config struct {
	BaseURL string

	Timeout time.Duration

	HTTPClient *http.Client
}

type Source string

const (
	SourceCompany Source = "COMPANY"

	SourceBusiness Source = "BUSINESS"
)

type Registration struct {
	Source Source

	TaxID string

	Name string

	Address string

	SetupDate time.Time

	OrganizationType string

	StatusCode, StatusText string

	SuspendedFrom, SuspendedUntil time.Time
}

type Client struct {
	base    *url.URL
	timeout time.Duration
	http    *http.Client
}

func New(cfg Config) (*Client, error) {
	raw := cfg.BaseURL
	if raw == "" {
		raw = DefaultBaseURL
	}
	base, err := url.Parse(raw)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Host == "" {
		return nil, errors.New("gcis：BaseURL 必須是含 scheme 與主機的網址")
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	return &Client{base: base, timeout: timeout, http: hc}, nil
}

var taxIDRe = regexp.MustCompile(`^[0-9]{8}$`)

func (c *Client) Lookup(ctx context.Context, taxID string) (reg Registration, found bool, err error) {
	if !taxIDRe.MatchString(taxID) {
		return Registration{}, false, ErrInvalidTaxID
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	defer func() {
		if err != nil && !errors.Is(err, ErrInvalidTaxID) {
			reg, found = Registration{}, false
			if parent := ctx.Err(); errors.Is(parent, context.Canceled) {
				err = parent
			} else if !errors.Is(err, ErrUnavailable) {
				err = fmt.Errorf("%w：%w", ErrUnavailable, err)
			}
		}
	}()
	raw, err := c.fetchOne(ctx, companyOid, "Business_Accounting_NO", taxID)
	if err != nil {
		return Registration{}, false, err
	}
	if raw != nil {
		var company struct {
			TaxID    string `json:"Business_Accounting_NO"`
			Name     string `json:"Company_Name"`
			Location string `json:"Company_Location"`
			Setup    string `json:"Company_Setup_Date"`
			Status   string `json:"Company_Status_Desc"`
			SusBeg   string `json:"Sus_Beg_Date"`
			SusEnd   string `json:"Sus_End_Date"`
		}
		if err := json.Unmarshal(raw, &company); err != nil {
			return Registration{}, false, fmt.Errorf("解析公司登記資料：%w", err)
		}
		if err := checkRecord(taxID, company.TaxID, company.Name); err != nil {
			return Registration{}, false, err
		}
		return Registration{
			Source: SourceCompany, TaxID: company.TaxID, Name: company.Name, Address: company.Location,
			SetupDate: parseRepublicDate(company.Setup), OrganizationType: companyType(company.Name), StatusText: company.Status,
			SuspendedFrom: parseRepublicDate(company.SusBeg), SuspendedUntil: parseRepublicDate(company.SusEnd),
		}, true, nil
	}
	raw, err = c.fetchOne(ctx, businessOid, "President_No", taxID)
	if err != nil {
		return Registration{}, false, err
	}
	if raw == nil {
		return Registration{}, false, nil
	}
	var business struct {
		TaxID    string `json:"President_No"`
		Name     string `json:"Business_Name"`
		Address  string `json:"Business_Address"`
		Approved string `json:"Business_Setup_Approve_Date"`
		Type     string `json:"Business_Organization_Type_Desc"`
		Status   string `json:"Business_Current_Status"`
		Desc     string `json:"Business_Current_Status_Desc"`
	}
	if err := json.Unmarshal(raw, &business); err != nil {
		return Registration{}, false, fmt.Errorf("解析商業登記資料：%w", err)
	}
	if err := checkRecord(taxID, business.TaxID, business.Name); err != nil {
		return Registration{}, false, err
	}
	return Registration{
		Source: SourceBusiness, TaxID: business.TaxID, Name: business.Name, Address: business.Address,
		SetupDate: parseRepublicDate(business.Approved), OrganizationType: business.Type,
		StatusCode: business.Status, StatusText: business.Desc,
	}, true, nil
}

func checkRecord(asked, got, name string) error {
	if got != asked || strings.TrimSpace(name) == "" {
		return errors.New("資料來源回的不是查詢的統編，或沒有名稱")
	}
	return nil
}

var controlChars = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f]`)

func (c *Client) fetchOne(ctx context.Context, oid, field, taxID string) (json.RawMessage, error) {
	u := *c.base
	u.Path = strings.TrimRight(u.Path, "/") + "/od/data/api/" + oid
	u.RawQuery = "$format=json&$filter=" + url.PathEscape(field+" eq "+taxID) + "&$skip=0&$top=1"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			return nil, fmt.Errorf("資料來源連線失敗：%w", ue.Err)
		}
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("資料來源回應 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxResponse {
		return nil, errors.New("資料來源的回應過大")
	}
	body = controlChars.ReplaceAll(body, nil)
	if len(strings.TrimSpace(string(body))) == 0 {
		return nil, nil
	}
	var records []json.RawMessage
	if err := json.Unmarshal(body, &records); err != nil {
		return nil, fmt.Errorf("資料來源的回應不是預期的格式：%w", err)
	}
	if len(records) == 0 {
		return nil, nil
	}
	return records[0], nil
}

func parseRepublicDate(s string) time.Time {
	if len(s) != 7 {
		return time.Time{}
	}
	year, err := strconv.Atoi(s[:3])
	if err != nil || year < 1 {
		return time.Time{}
	}
	month, err := strconv.Atoi(s[3:5])
	if err != nil {
		return time.Time{}
	}
	day, err := strconv.Atoi(s[5:7])
	if err != nil {
		return time.Time{}
	}
	d := time.Date(year+1911, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if d.Year() != year+1911 || int(d.Month()) != month || d.Day() != day {
		return time.Time{}
	}
	return d
}

var companyTypes = []string{"股份有限公司", "有限合夥", "無限公司", "兩合公司", "有限公司"}

func companyType(name string) string {
	for _, t := range companyTypes {
		if strings.HasSuffix(name, t) {
			return t
		}
	}
	return ""
}
