package version

import "testing"

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.4.2", "0.4.2", 0},
		{"0.4.2", "0.10.0", -1},
		{"0.10.0", "0.4.2", 1},
		{"v23.6.0", "23.6", 0},
		{"23.6", "23.6.0", 0},
		{"23.6", "22.1.0", 1},
		{"dev", "0.4.2", 0},     // non-numeric compares as equal
		{"1.2.3-x", "1.2.3", 0}, // non-numeric suffix compares as equal
		{"", "", 0},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestAtLeast(t *testing.T) {
	if !AtLeast("23.6.0", "23.6") {
		t.Error("23.6.0 must satisfy >= 23.6")
	}
	if AtLeast("22.1.0", "23.6") {
		t.Error("22.1.0 must not satisfy >= 23.6")
	}
	if !AtLeast("dev-build", "23.6") {
		t.Error("unparseable versions must pass (informational checks)")
	}
}
