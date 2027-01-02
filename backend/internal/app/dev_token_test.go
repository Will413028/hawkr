package app

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeDevSessions struct {
	live    map[ids.AccountID]bool
	created int
	next    int64
}

func (f *fakeDevSessions) DevSession(_ context.Context, id ids.AccountID) (string, error) {
	if !f.live[id] {
		return "", apperr.DeveloperOnly(apperr.KindNotFound, fmt.Sprintf("account %s does not exist", id))
	}
	return "tok-for-account", nil
}

func (f *fakeDevSessions) DevNewAccount(context.Context) (ids.AccountID, error) {
	f.created++
	f.next++
	id := idfixture.Account(500 + f.next)
	f.live[id] = true
	return id, nil
}

func TestIssueCustomerTokenForExistingAccount(t *testing.T) {
	f := &fakeDevSessions{live: map[ids.AccountID]bool{idfixture.Account(2001): true}}
	var out, errOut bytes.Buffer
	if err := issueCustomerToken(t.Context(), f, idfixture.Account(2001), &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if out.String() != "tok-for-account\n" || errOut.Len() != 0 || f.created != 0 {
		t.Errorf("out = %q, err = %q, 建立 %d 個帳號", out.String(), errOut.String(), f.created)
	}
}

func TestIssueCustomerTokenRefusesAMissingAccount(t *testing.T) {
	f := &fakeDevSessions{live: map[ids.AccountID]bool{}}
	var out, errOut bytes.Buffer
	err := issueCustomerToken(t.Context(), f, idfixture.Account(999999), &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), idfixture.Account(999999).String()) {
		t.Fatalf("err = %v，預期帶帳號 ID 的錯誤", err)
	}
	if f.created != 0 || out.Len() != 0 {
		t.Errorf("建立 %d 個帳號、stdout = %q，預期都沒有", f.created, out.String())
	}
}

func TestIssueCustomerTokenCreatesAnAccountOnlyWithoutAccountFlag(t *testing.T) {
	f := &fakeDevSessions{live: map[ids.AccountID]bool{}}
	var out, errOut bytes.Buffer
	if err := issueCustomerToken(t.Context(), f, idfixture.Account(0), &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if f.created != 1 || out.String() != "tok-for-account\n" || !strings.Contains(errOut.String(), idfixture.Account(501).String()) {
		t.Errorf("建立 %d、out = %q、err = %q", f.created, out.String(), errOut.String())
	}
}

func TestParseDevTokenArgs(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		want    devTokenOptions
		wantErr string
	}{
		{nil, devTokenOptions{user: "dev_buyer"}, ""},
		{[]string{"-account", idfixture.Account(2001).String()}, devTokenOptions{user: "dev_buyer", account: idfixture.Account(2001)}, ""},
		{[]string{"-admin", "-user", "dev_ops"}, devTokenOptions{admin: true, user: "dev_ops"}, ""},
		{[]string{"-user", "dev_account_2001"}, devTokenOptions{}, "-account"},
		{[]string{"-admin", "-account", idfixture.Account(1).String()}, devTokenOptions{}, "不能與 -admin"},
		{[]string{"-account", uuid.Nil().String()}, devTokenOptions{}, "36 字元的 uuid"},
		{[]string{"-account", "2001"}, devTokenOptions{}, "36 字元的 uuid"},
	} {
		got, err := parseDevTokenArgs(tc.args)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("%v：err = %v，預期含 %q", tc.args, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%v：got %+v, %v，預期 %+v", tc.args, got, err, tc.want)
		}
	}
}
