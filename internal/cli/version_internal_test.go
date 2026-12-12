package cli

import "testing"

func TestModuleBuildVersion(t *testing.T) {
	cases := map[string]string{
		"":            "dev",
		"(devel)":     "dev",
		"v0.9.1":      "0.9.1",
		"v1.0.0-rc.1": "1.0.0-rc.1",
		// Local checkout builds: pseudo-versions and dirty build metadata.
		"v0.9.1-0.20261211231815-25c4295900e9":       "dev",
		"v0.9.1-0.20261211231815-25c4295900e9+dirty": "dev",
		"v0.0.0-20261211231815-25c4295900e9":         "dev",
		"v1.0.0-rc.1.0.20261211231815-25c4295900e9":  "dev",
		"v0.9.1+dirty": "dev",
	}
	for in, want := range cases {
		if got := moduleBuildVersion(in); got != want {
			t.Errorf("moduleBuildVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
