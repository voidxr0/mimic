package upd

import "testing"

func TestNewer(t *testing.T) {
	cases := []struct {
		current, latest string
		want            bool
	}{
		{"v1.0.2", "v1.0.3", true},
		{"v1.0.2", "v1.0.2", false},
		{"v1.0.3", "v1.0.2", false},
		{"v1.0.9", "v1.0.10", true},
		{"v1.9.9", "v2.0.0", true},
		{"v1.0", "v1.0.1", true},
		{"v1.0.0", "v1.0", false},
		{"dev", "v1.0.2", true},
		{"", "v1.0.2", true},
		{"v1.0.2", "", false},
		{"v1.0.2", "not-a-version", false},
		{"1.2.3-4-gabc123", "v1.2.4", true},
	}
	for _, c := range cases {
		if got := Newer(c.current, c.latest); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.current, c.latest, got, c.want)
		}
	}
}

func TestTagFromURL(t *testing.T) {
	cases := []struct{ raw, want string }{
		{"https://github.com/voidxr0/mimic/releases/tag/v1.0.2", "v1.0.2"},
		{"https://github.com/voidxr0/mimic/releases/tag/v1.0.2/", "v1.0.2"},
		{"/voidxr0/mimic/releases/tag/v2.0?x=1", "v2.0"},
		{"", ""},
		{"https://github.com/voidxr0/mimic/releases", ""},
	}
	for _, c := range cases {
		if got := TagFromURL(c.raw); got != c.want {
			t.Errorf("TagFromURL(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}

func TestExeURL(t *testing.T) {
	if got := ExeURL("v1.2.3"); got != ReleasePrefix+"v1.2.3/dist/mimic.exe" {
		t.Fatalf("ExeURL = %q", got)
	}
	if got := ExeURL("  "); got != "" {
		t.Fatalf("ExeURL of a blank tag = %q, want empty", got)
	}
}
