package characterization

import "testing"

func TestScenarioList(t *testing.T) {
	if len(scenarios) != 33 {
		t.Fatalf("情境 = %d 條，計畫約定 33 條（28＋封鎖 5）", len(scenarios))
	}
	seen := map[string]bool{}
	for _, s := range scenarios {
		if seen[s.Name] {
			t.Errorf("情境名稱重複：%s", s.Name)
		}
		seen[s.Name] = true
	}
}
