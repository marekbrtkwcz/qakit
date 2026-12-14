package engine

import (
	"strings"
	"testing"
)

func TestExplainAuditRule(t *testing.T) {
	res, err := Explain("skip-test")
	if err != nil {
		t.Fatalf("Explain(skip-test) error: %v", err)
	}
	if res.Kind != ExplainKindAuditRule || res.AuditRule == nil {
		t.Fatalf("expected audit-rule kind, got %+v", res)
	}
	if res.AuditRule.Rule != AuditRuleSkipTest || res.AuditRule.Fix == "" {
		t.Fatalf("unexpected rule explanation: %+v", res.AuditRule)
	}
}

func TestExplainPreset(t *testing.T) {
	res, err := Explain("web-e2e")
	if err != nil {
		t.Fatalf("Explain(web-e2e) error: %v", err)
	}
	if res.Kind != ExplainKindPreset || res.Preset == nil {
		t.Fatalf("expected preset kind, got %+v", res)
	}
	if res.Preset.Name != "web-e2e" || res.Preset.Description == "" {
		t.Fatalf("unexpected preset info: %+v", res.Preset)
	}
	if len(res.Preset.Files) == 0 {
		t.Fatal("web-e2e preset should list installed files")
	}
	if len(res.Preset.Requires) == 0 {
		t.Fatal("web-e2e preset should list required tools")
	}
}

func TestExplainModule(t *testing.T) {
	res, err := Explain("mutation")
	if err != nil {
		t.Fatalf("Explain(mutation) error: %v", err)
	}
	if res.Kind != ExplainKindModule || res.Module == nil {
		t.Fatalf("expected module kind, got %+v", res)
	}
	if res.Module.Name != "mutation" || res.Module.Description == "" {
		t.Fatalf("unexpected module info: %+v", res.Module)
	}
}

func TestExplainUnknownName(t *testing.T) {
	_, err := Explain("no-such-thing")
	if err == nil {
		t.Fatal("expected an error for an unknown name")
	}
	if !strings.Contains(err.Error(), "web-e2e") || !strings.Contains(err.Error(), "mutation") {
		t.Fatalf("error should list available presets and modules, got: %v", err)
	}
}
