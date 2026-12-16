package otel

import (
	"os"
	"testing"
)

func TestInstanceID_PrefersPodNameOverHostname(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Skipf("os.Hostname unavailable: %v", err)
	}
	const override = "account-service-7bdf7b65ff-fw45w"
	if override == host {
		t.Skip("本機 hostname 恰好等於測試用的覆寫值，此案無鑑別力")
	}

	t.Setenv("POD_NAME", override)
	if got := instanceID(); got != override {
		t.Errorf("instanceID() = %q, want %q（POD_NAME 必須優先於 hostname）", got, override)
	}
}

func TestInstanceID_FallsBackToHostname(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Skipf("os.Hostname unavailable: %v", err)
	}
	t.Setenv("POD_NAME", "")
	if got := instanceID(); got != host {
		t.Errorf("instanceID() = %q, want hostname %q", got, host)
	}
}

func TestNewServiceResource_CarriesInstanceID(t *testing.T) {
	t.Setenv("POD_NAME", "seller-service-abc123")
	res := newServiceResource("seller-service")

	var got string
	for _, kv := range res.Attributes() {
		if string(kv.Key) == "service.instance.id" {
			got = kv.Value.AsString()
		}
	}
	if got != "seller-service-abc123" {
		t.Errorf("resource 的 service.instance.id = %q, want %q；"+
			"少了它，同一個服務的每個 pod 在 Prometheus 裡會塌成同一條 series", got, "seller-service-abc123")
	}
}
