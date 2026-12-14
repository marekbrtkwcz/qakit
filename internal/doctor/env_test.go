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
