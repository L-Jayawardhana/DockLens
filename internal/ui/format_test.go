package ui

import "testing"

func TestTruncate(t *testing.T) {
	if got := truncate("héllo wörld", 8); got != "héllo..." {
		t.Errorf("got %q", got)
	}
	if got := truncate("short", 10); got != "short" {
		t.Errorf("got %q", got)
	}
	if got := truncate("abc", 0); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{512: "512B", 1024: "1.0KB", 1536 * 1024: "1.5MB"}
	for in, want := range cases {
		if got := formatBytes(in); got != want {
			t.Errorf("formatBytes(%d) = %q; want %q", in, got, want)
		}
	}
}
