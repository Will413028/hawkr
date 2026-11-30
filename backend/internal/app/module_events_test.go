package app

import "testing"

func TestSubscribeAppEventsRejectsIncompleteWiring(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("incomplete event wiring did not fail during construction")
		}
	}()
	subscribeAppEvents(appEventWiring{})
}
