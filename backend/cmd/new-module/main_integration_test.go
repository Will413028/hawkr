//go:build integration

package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestGeneratedCharacterizationSetupRuns(t *testing.T) {
	bin, dir := buildGeneratedCharacterization(t)
	cmd := exec.CommandContext(t.Context(), bin, "-test.run", "^TestMonolith$", "-test.v")
	cmd.Dir = dir
	cmd.Env = os.Environ()
	out, _ := cmd.CombinedOutput()
	if !strings.Contains(string(out), "沒有任何情境") || strings.Contains(string(out), "panic") {
		t.Fatalf("產生的特性測試的組裝沒有跑到 ch.Run（或 panic）：\n%s", out)
	}
}
