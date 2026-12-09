package doctor_test

import (
	"errors"
	"testing"

	"github.com/marekbrtkwcz/qakit/internal/doctor"
)

func TestRunChecksRequestedToolsAndOSHints(t *testing.T) {
	lookup := func(bin string) (string, error) {
		if bin == "git" || bin == "claude" {
			return "/usr/local/bin/" + bin, nil
		}
		return "", errors.New("not found")
	}

	results, err := doctor.Run([]string{"git", "claude", "vibe"}, "windows", lookup)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("expected 3 results, got %d", len(results))
	}
	if !results[0].Found || results[0].Tool.Name != "git" {
		t.Fatalf("expected git to be found, got %+v", results[0])
	}
	if !results[1].Found || results[1].Tool.Name != "claude" {
		t.Fatalf("expected claude to be found, got %+v", results[1])
	}
	if results[2].Found || results[2].InstallHint == "" {
		t.Fatalf("expected vibe to be missing with install hint, got %+v", results[2])
	}
}

func TestRunRejectsUnknownTool(t *testing.T) {
	_, err := doctor.Run([]string{"nonexistent-tool"}, "linux", nil)
	if err == nil {
		t.Fatal("expected error for unknown tool, got nil")
	}
}
