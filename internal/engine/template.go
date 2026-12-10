package engine

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"strings"
)

type templateVars struct {
	ProjectName string
	GoModule    string
}

// resolveTemplateVars derives deterministic projectName and goModule values
// from the target directory, existing go.mod (if present), and explicit overrides.
func resolveTemplateVars(dir, explicitGoModule string) templateVars {
	absDir, err := filepath.Abs(dir)
	base := filepath.Base(dir)
	if err == nil && absDir != "" {
		base = filepath.Base(absDir)
	}
	projectName := sanitizePackageName(base)

	goModule := strings.TrimSpace(explicitGoModule)
	if goModule == "" {
		goModule = readExistingGoModule(dir)
	}
	if goModule == "" {
		goModule = "example.com/" + projectName
	}

	return templateVars{
		ProjectName: projectName,
		GoModule:    goModule,
	}
}

func applyTemplateVars(content []byte, vars templateVars) []byte {
	if !bytes.Contains(content, []byte("{{")) {
		return content
	}
	s := string(content)
	s = strings.ReplaceAll(s, "{{projectName}}", vars.ProjectName)
	s = strings.ReplaceAll(s, "{{goModule}}", vars.GoModule)
	return []byte(s)
}

func readExistingGoModule(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "module ") {
			mod := strings.TrimSpace(strings.TrimPrefix(line, "module "))
			if idx := strings.Index(mod, "//"); idx >= 0 {
				mod = strings.TrimSpace(mod[:idx])
			}
			mod = strings.Trim(mod, `"`)
			if mod != "" {
				return mod
			}
		}
	}
	return ""
}

func sanitizePackageName(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	var sb strings.Builder
	prevDash := false
	for _, r := range raw {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			sb.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == ' ' || r == '.':
			if sb.Len() > 0 && !prevDash {
				sb.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(sb.String(), "-")
	if out == "" {
		return "qa-project"
	}
	return out
}
