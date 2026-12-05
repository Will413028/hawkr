package app

import (
	"strings"
	"testing"
)

func TestAssembliesRejectMissingRequiredDependencies(t *testing.T) {
	t.Run("serve", func(t *testing.T) {
		_, err := assembleServeGraph(serveAssemblyDeps{})
		if err == nil || !strings.Contains(err.Error(), "DB") {
			t.Fatalf("serve assembly error = %v", err)
		}
	})
	t.Run("worker", func(t *testing.T) {
		_, err := assembleWorkerGraph(workerAssemblyDeps{})
		if err == nil || !strings.Contains(err.Error(), "DB") {
			t.Fatalf("worker assembly error = %v", err)
		}
	})
}
