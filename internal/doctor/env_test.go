package doctor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckEnvValidatesExampleWithoutLeakingValues(t *testing.T) {
	dir := t.TempDir()
	example := `# Sample environment
BASE_URL=http://localhost:3000
export API_KEY=replace-me
MISSING_VAR=
`
	dotenv := "BASE_URL=\"https://staging.example.test\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte(example), 0o644); err != nil {
		t.Fatalf("write .env.example: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(dotenv), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	t.Setenv("API_KEY", "super-secret-value-never-print")
	t.Setenv("MISSING_VAR", "")

	rep, err := CheckEnv(dir)
	if err != nil {
		t.Fatalf("CheckEnv: %v", err)
	}
	if !rep.Exists || rep.Total != 3 || rep.SetCount != 2 || rep.Missing != 1 {
		t.Fatalf("unexpected EnvReport: %+v", rep)
	}

	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), "super-secret-value-never-print") || strings.Contains(string(raw), "staging.example.test") {
		t.Fatalf("EnvReport must never leak secret values: %s", string(raw))
	}

	byName := map[string]EnvVarCheck{}
	for _, v := range rep.Vars {
		byName[v.Name] = v
	}
	if got := byName["API_KEY"]; !got.Set || got.Source != "env" {
		t.Errorf("API_KEY: expected set=true source=env, got %+v", got)
	}
	if got := byName["BASE_URL"]; !got.Set || got.Source != ".env" {
		t.Errorf("BASE_URL: expected set=true source=.env, got %+v", got)
	}
	if got := byName["MISSING_VAR"]; got.Set || got.Source != "missing" {
		t.Errorf("MISSING_VAR: expected set=false source=missing, got %+v", got)
	}
}

func TestCheckEnvInlineComments(t *testing.T) {
	dir := t.TempDir()
	example := "API_KEY=\nBASE_URL=\nQUOTED=\n"
	// Standard dotenv: an unquoted value ends at a '#' that starts the value or
	// follows whitespace; a quoted value keeps everything between the quotes.
	dotenv := "API_KEY= # fill me in\nBASE_URL=http://localhost:3000 # local dev\nQUOTED=\"# not a comment\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte(example), 0o644); err != nil {
		t.Fatalf("write .env.example: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(dotenv), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	t.Setenv("API_KEY", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("QUOTED", "")

	rep, err := CheckEnv(dir)
	if err != nil {
		t.Fatalf("CheckEnv: %v", err)
	}
	byName := map[string]EnvVarCheck{}
	for _, v := range rep.Vars {
		byName[v.Name] = v
	}
	if got := byName["API_KEY"]; got.Set || got.Source != "missing" {
		t.Errorf("API_KEY= # fill me in must be empty (missing), got %+v", got)
	}
	if got := byName["BASE_URL"]; !got.Set || got.Source != ".env" {
		t.Errorf("BASE_URL must keep 'http://localhost:3000' and be set from .env, got %+v", got)
	}
	if got := byName["QUOTED"]; !got.Set || got.Source != ".env" {
		t.Errorf("quoted '# not a comment' is a real value, got %+v", got)
	}
	if rep.SetCount != 2 || rep.Missing != 1 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
}

func TestCheckEnvNoExampleFile(t *testing.T) {
	rep, err := CheckEnv(t.TempDir())
	if err != nil {
		t.Fatalf("CheckEnv: %v", err)
	}
	if rep.Exists || rep.Missing != 0 {
		t.Fatalf("expected exists=false, missing=0; got %+v", rep)
	}
}

func TestCheckEnvPlaceholderValuesAreMissing(t *testing.T) {
	dir := t.TempDir()
	example := "API_KEY=\nDB_URL=\nTOKEN=\nPLAIN=\n"
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte(example), 0o644); err != nil {
		t.Fatal(err)
	}
	dotenv := "API_KEY=changeme\nDB_URL=xxx\nTOKEN=TODO fill in\nPLAIN=real-value\n"
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(dotenv), 0o600); err != nil {
		t.Fatal(err)
	}

	rep, err := CheckEnv(dir)
	if err != nil {
		t.Fatalf("CheckEnv: %v", err)
	}
	if rep.SetCount != 1 || rep.Missing != 3 {
		t.Fatalf("placeholders must count as missing: %+v", rep)
	}
	byName := map[string]EnvVarCheck{}
	for _, v := range rep.Vars {
		byName[v.Name] = v
	}
	for _, name := range []string{"API_KEY", "DB_URL", "TOKEN"} {
		v := byName[name]
		if v.Set || v.Source != "missing" || !v.Placeholder {
			t.Errorf("%s: expected missing+placeholder, got %+v", name, v)
		}
	}
	if v := byName["PLAIN"]; !v.Set || v.Source != ".env" || v.Placeholder {
		t.Errorf("PLAIN: expected set from .env without placeholder flag, got %+v", v)
	}

	// Placeholders from the process environment are missing too, and more
	// placeholder shapes are recognized.
	for name, val := range map[string]string{
		"ENV_PLACEHOLDER":  "your-api-key",
		"ENV_PLACEHOLDER2": "<token>",
		"ENV_PLACEHOLDER3": "FIXME later",
		"ENV_PLACEHOLDER4": "Placeholder",
		"ENV_PLACEHOLDER5": "password",
		"ENV_REAL":         "a-real-value-123",
	} {
		t.Setenv(name, val)
	}
	example2 := "ENV_PLACEHOLDER=\nENV_PLACEHOLDER2=\nENV_PLACEHOLDER3=\nENV_PLACEHOLDER4=\nENV_PLACEHOLDER5=\nENV_REAL=\n"
	if err := os.WriteFile(filepath.Join(dir, ".env.example"), []byte(example2), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, ".env")); err != nil {
		t.Fatal(err)
	}
	rep2, err := CheckEnv(dir)
	if err != nil {
		t.Fatalf("CheckEnv: %v", err)
	}
	if rep2.SetCount != 1 || rep2.Missing != 5 {
		t.Fatalf("env placeholders must count as missing: %+v", rep2)
	}
}
