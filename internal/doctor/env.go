package doctor

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// EnvVarCheck reports whether one variable declared in .env.example is
// populated in the process environment or local .env file. Values are never
// stored or printed so secrets cannot leak into terminal or JSON output.
type EnvVarCheck struct {
	Name   string `json:"name"`
	Set    bool   `json:"set"`
	Source string `json:"source"` // "env" | ".env" | "missing"
	// Placeholder is true when the variable has a value but that value is an
	// obvious placeholder (changeme, xxx, TODO, your-key-here, <api-key>):
	// the variable is reported as missing, never as set.
	Placeholder bool `json:"placeholder,omitempty"`
}

// EnvReport summarizes `.env.example` validation for `qakit doctor --env`.
type EnvReport struct {
	ExamplePath string        `json:"examplePath"`
	Exists      bool          `json:"exists"`
	Total       int           `json:"total"`
	SetCount    int           `json:"set"`
	Missing     int           `json:"missing"`
	Vars        []EnvVarCheck `json:"vars,omitempty"`
}

// CheckEnv reads <dir>/.env.example and verifies every declared variable name
// has a non-empty value in the current environment or in <dir>/.env.
func CheckEnv(dir string) (EnvReport, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	examplePath := filepath.Join(dir, ".env.example")
	rep := EnvReport{ExamplePath: filepath.ToSlash(examplePath)}

	keys, err := parseEnvKeys(examplePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return rep, nil
		}
		return EnvReport{}, fmt.Errorf("read %s: %w", examplePath, err)
	}
	rep.Exists = true
	rep.Total = len(keys)

	dotenvVals, err := parseEnvFileValues(filepath.Join(dir, ".env"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return EnvReport{}, fmt.Errorf("read .env: %w", err)
	}

	rep.Vars = make([]EnvVarCheck, 0, len(keys))
	for _, k := range keys {
		check := EnvVarCheck{Name: k, Source: "missing"}
		if v, ok := os.LookupEnv(k); ok && strings.TrimSpace(v) != "" && !isPlaceholderEnvValue(v) {
			check.Set = true
			check.Source = "env"
			rep.SetCount++
		} else if v, ok := os.LookupEnv(k); ok && isPlaceholderEnvValue(v) {
			check.Placeholder = true
			rep.Missing++
		} else if v, ok := dotenvVals[k]; ok && strings.TrimSpace(v) != "" && !isPlaceholderEnvValue(v) {
			check.Set = true
			check.Source = ".env"
			rep.SetCount++
		} else if v, ok := dotenvVals[k]; ok && isPlaceholderEnvValue(v) {
			check.Placeholder = true
			rep.Missing++
		} else {
			rep.Missing++
		}
		rep.Vars = append(rep.Vars, check)
	}
	return rep, nil
}

// placeholderExactValues are values that are never a real configuration.
var placeholderExactValues = map[string]bool{
	"changeme": true, "change-me": true, "change_me": true,
	"xxx": true, "todo": true, "fixme": true, "tbd": true,
	"placeholder": true, "dummy": true, "example": true, "sample": true,
	"none": true, "null": true,
	// Whole-value credential words are placeholders, not real secrets.
	"password": true, "passwd": true, "secret": true, "token": true,
	"apikey": true, "api-key": true, "api_key": true, "key": true,
}

// isPlaceholderEnvValue reports whether v is an obvious placeholder rather
// than a real value: a known placeholder word, a run of only x/X characters,
// a your-*/my-* style placeholder, an embedded TODO/FIXME, or an angle-
// bracketed token like <api-key> copied from .env.example.
func isPlaceholderEnvValue(v string) bool {
	t := strings.TrimSpace(v)
	if t == "" {
		return false
	}
	lower := strings.ToLower(t)
	if placeholderExactValues[lower] {
		return true
	}
	if len(t) >= 3 && strings.Trim(t, "xX") == "" {
		return true
	}
	for _, prefix := range []string{"your-", "your_", "your ", "my-", "my_", "my "} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	if strings.Contains(lower, "todo") || strings.Contains(lower, "fixme") {
		return true
	}
	if strings.HasPrefix(t, "<") && strings.HasSuffix(t, ">") {
		return true
	}
	return false
}

func parseEnvKeys(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	seen := map[string]bool{}
	var keys []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		key, _, ok := splitEnvLine(scanner.Text())
		if !ok || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return keys, scanner.Err()
}

func parseEnvFileValues(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	out := map[string]string{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		key, val, ok := splitEnvLine(scanner.Text())
		if !ok {
			continue
		}
		out[key] = val
	}
	return out, scanner.Err()
}

func splitEnvLine(line string) (key, val string, ok bool) {
	s := strings.TrimSpace(line)
	if s == "" || strings.HasPrefix(s, "#") {
		return "", "", false
	}
	s = strings.TrimPrefix(s, "export ")
	s = strings.TrimSpace(s)
	idx := strings.IndexByte(s, '=')
	if idx <= 0 {
		return "", "", false
	}
	key = strings.TrimSpace(s[:idx])
	if key == "" || strings.ContainsAny(key, " \t") {
		return "", "", false
	}
	val = strings.TrimSpace(s[idx+1:])
	if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
		// Quoted values are literal: an inline comment inside quotes is part of the value.
		val = val[1 : len(val)-1]
	} else {
		// Unquoted values follow standard dotenv: a '#' starting the value or
		// preceded by whitespace begins an inline comment, so "KEY= # note"
		// and "KEY=value # note" yield "" and "value" respectively.
		if strings.HasPrefix(val, "#") {
			val = ""
		} else if i := strings.IndexByte(val, '#'); i > 0 && (val[i-1] == ' ' || val[i-1] == '\t') {
			val = strings.TrimSpace(val[:i])
		}
	}
	return key, val, true
}
