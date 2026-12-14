package engine

import (
	"fmt"
	"strings"

	"github.com/marekbrtkwcz/qakit/assets"
	"github.com/marekbrtkwcz/qakit/internal/doctor"
)

// ExplainKind classifies what a name passed to `qakit explain <name>` refers to.
type ExplainKind string

const (
	ExplainKindAuditRule ExplainKind = "audit-rule"
	ExplainKindPreset    ExplainKind = "preset"
	ExplainKindModule    ExplainKind = "module"
)

// ExplainResult is the unified explanation returned by Explain: exactly one of
// AuditRule, Preset, or Module is set, matching Kind.
type ExplainResult struct {
	Kind      ExplainKind           `json:"kind"`
	Name      string                `json:"name"`
	AuditRule *AuditRuleExplanation `json:"auditRule,omitempty"`
	Preset    *VerbosePresetInfo    `json:"preset,omitempty"`
	Module    *VerboseModuleInfo    `json:"module,omitempty"`
}

// Explain resolves name as an audit rule, an embedded preset, or an attachable
// module (in that order) and returns its explanation. An unknown name is a hard
// error listing the available presets and modules.
func Explain(name string) (ExplainResult, error) {
	if exp, err := ExplainAuditRule(name); err == nil {
		return ExplainResult{Kind: ExplainKindAuditRule, Name: string(exp.Rule), AuditRule: &exp}, nil
	}
	for _, p := range assets.AvailablePresets() {
		if p != name {
			continue
		}
		vp := VerbosePresetInfo{PresetInfo: PresetInfo{Name: p, Description: presetDescription(p)}}
		vp.Files = presetFiles(p)
		vp.Skills = presetSkills(p)
		vp.Requires, vp.MinVersions = doctor.RequiredToolsForPreset(p)
		return ExplainResult{Kind: ExplainKindPreset, Name: p, Preset: &vp}, nil
	}
	for _, m := range assets.AvailableModules() {
		if m != name {
			continue
		}
		info, err := assets.LoadModuleInfo(m)
		if err != nil {
			return ExplainResult{}, err
		}
		vm := VerboseModuleInfo{ModuleCatalogEntry: ModuleCatalogEntry{
			Name:        info.Name,
			Description: info.Description,
			Presets:     info.Presets,
		}}
		classifyModuleContent(&vm)
		return ExplainResult{Kind: ExplainKindModule, Name: m, Module: &vm}, nil
	}
	return ExplainResult{}, fmt.Errorf("unknown name %q: not an audit rule, preset, or module (presets: %s; modules: %s)",
		name, strings.Join(assets.AvailablePresets(), ", "), strings.Join(assets.AvailableModules(), ", "))
}
