package grpcclient

import (
	"testing"

	"google.golang.org/grpc"
)

func TestDial_PrependsInsecureTransportCredentials(t *testing.T) {
	conn, err := Dial("localhost:50051")
	if err != nil {
		t.Fatalf("Dial() error = %v, want nil (insecure credentials should be applied automatically)", err)
	}
	defer conn.Close()
}

func TestDial_PassesTargetThrough(t *testing.T) {
	const target = "media-service.internal:9090"
	conn, err := Dial(target)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()
	if got := conn.Target(); got != target {
		t.Errorf("conn.Target() = %q, want %q", got, target)
	}
}

func TestDial_ForwardsCallerSuppliedDialOptions(t *testing.T) {
	_, err := Dial("localhost:50051", grpc.WithDefaultServiceConfig(`{not valid json`))
	if err == nil {
		t.Fatal("Dial() error = nil, want an error from the malformed default service config passed through opts")
	}
}
