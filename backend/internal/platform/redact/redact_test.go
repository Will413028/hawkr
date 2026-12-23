package redact

import (
	"reflect"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
)

func TestName(t *testing.T) {
	for name, want := range map[string]string{
		"": "", "王": "***", "王明": "王***", "王小明": "王***明", "歐陽小明": "歐***明",
		"A": "***", "Al": "A***", "Amy": "A***y", "John Smith": "J***h",
	} {
		if got := Name(name); got != want {
			t.Errorf("Name(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestPhone(t *testing.T) {
	for phone, want := range map[string]string{
		"": "", "0912345678": "***-678", "022345678": "***-678", "12345678": "***", "678": "***",
	} {
		if got := Phone(phone); got != want {
			t.Errorf("Phone(%q) = %q, want %q", phone, got, want)
		}
	}
}

func TestEmail(t *testing.T) {
	for email, want := range map[string]string{
		"": "", "will@example.com": "w***@example.com", "ab@mail.example.com.tw": "a***@mail.example.com.tw",
		"w@example.com": "***@example.com", "王小明@example.com": "王***@example.com", "@example.com": "***@example.com",
		"not-an-email": "***", `"a@b"@example.com`: `"***@example.com`,
	} {
		if got := Email(email); got != want {
			t.Errorf("Email(%q) = %q, want %q", email, got, want)
		}
	}
}

func TestAddressKeepsOnlyTheArea(t *testing.T) {
	full := postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010", PostalCode: "100", Lines: []string{"測試路 1 號"}}
	want := postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000010"}
	if got := Address(full); !reflect.DeepEqual(got, want) {
		t.Errorf("Address = %+v, want %+v", got, want)
	}
	if len(full.Lines) != 1 || full.PostalCode != "100" {
		t.Errorf("Address changed its input: %+v", full)
	}
}
