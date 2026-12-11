package overlay

import (
	"strings"
	"testing"
)

// FuzzValidateOverlayRef guards against git option injection: a repository
// URL or ref starting with "-" (e.g. --upload-pack=<cmd> from a tampered
// .qakit.json) must always be rejected before it reaches `git clone`.
func FuzzValidateOverlayRef(f *testing.F) {
	seeds := [][2]string{
		{"--upload-pack=touch /tmp/pwned", ""},
		{"--upload-pack=touch /tmp/pwned.git", "main"},
		{"-e", "main"},
		{"-", ""},
		{"--", "main"},
		{"https://example.com/overlay.git", "main"},
		{"https://example.com/overlay.git", "--upload-pack=evil"},
		{"git@example.com:team/overlay.git", "-oProxyCommand=evil"},
		{"file:///tmp/overlay", "--help"},
		{"local/overlay", ""},
		{"", ""},
		{"overlay.git#", "  "},
		{"--exec=cmd", "--upload-pack=x"},
	}
	for _, s := range seeds {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, repo, ref string) {
		err := validateOverlayRef(repo, ref)
		if strings.HasPrefix(repo, "-") && err == nil {
			t.Fatalf("validateOverlayRef(%q, %q) accepted a repository starting with '-'", repo, ref)
		}
		if ref != "" && strings.HasPrefix(ref, "-") && err == nil {
			t.Fatalf("validateOverlayRef(%q, %q) accepted a ref starting with '-'", repo, ref)
		}
		if err == nil && (strings.HasPrefix(repo, "-") || strings.HasPrefix(ref, "-")) {
			t.Fatalf("validateOverlayRef(%q, %q) = nil for an option-like value", repo, ref)
		}
	})
}

// FuzzSplitOverlayRef: splitting on the last "#" must round-trip the input.
func FuzzSplitOverlayRef(f *testing.F) {
	seeds := []string{
		"https://x.git",
		"https://x.git#main",
		"https://x.git#",
		"#main",
		"a#b#c",
		"",
		"local#ref with spaces",
		"git@x:y.git#--upload-pack=evil",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, source string) {
		repo, ref := splitOverlayRef(source)
		if idx := strings.LastIndex(source, "#"); idx > 0 {
			if repo != source[:idx] || ref != strings.TrimSpace(source[idx+1:]) {
				t.Fatalf("splitOverlayRef(%q) = (%q, %q), want (%q, %q)",
					source, repo, ref, source[:idx], strings.TrimSpace(source[idx+1:]))
			}
		} else if repo != source || ref != "" {
			t.Fatalf("splitOverlayRef(%q) = (%q, %q), want (%q, \"\")", source, repo, ref, source)
		}
	})
}
