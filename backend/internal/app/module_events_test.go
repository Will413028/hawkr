package app

import (
	"strings"
	"testing"
)

func TestSubscribeAppEventsRejectsIncompleteWiring(t *testing.T) {
	err := subscribeAppEvents(appEventWiring{})
	if err == nil || !strings.Contains(err.Error(), "Bus") {
		t.Fatalf("incomplete event wiring error = %v", err)
	}
}
