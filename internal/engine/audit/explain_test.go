package audit

import "testing"

func TestExplainCoversEverySARIFRule(t *testing.T) {
	all := ExplainAllRules()
	if len(all) != len(allSARIFRules) {
		t.Fatalf("ExplainAllRules returned %d rules, want %d", len(all), len(allSARIFRules))
	}
	for _, r := range allSARIFRules {
		exp, err := ExplainRule(string(r))
		if err != nil {
			t.Fatalf("ExplainRule(%q): %v", r, err)
		}
		if exp.Summary == "" || exp.Why == "" || exp.Fix == "" || exp.BadExample == "" || exp.GoodExample == "" {
			t.Errorf("incomplete explanation for %q: %+v", r, exp)
		}
	}
	if _, err := ExplainRule("nonexistent-rule"); err == nil {
		t.Fatalf("expected error for unknown rule")
	}
}
