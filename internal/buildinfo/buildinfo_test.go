package buildinfo

import (
	"strings"
	"testing"
)

func TestGetFillsDefaults(t *testing.T) {
	t.Parallel()

	info := Get()
	if info.Version == "" {
		t.Error("Version should never be empty")
	}
	if info.Commit == "" {
		t.Error("Commit should never be empty")
	}
	if info.GoVersion == "" {
		t.Error("GoVersion should never be empty")
	}
	if info.OS == "" || info.Arch == "" {
		t.Error("OS and Arch should never be empty")
	}
}

func TestStringIncludesVersionAndPlatform(t *testing.T) {
	t.Parallel()

	got := Get().String()
	if !strings.HasPrefix(got, "redivisor ") {
		t.Errorf("expected prefix 'redivisor ', got %q", got)
	}
	if !strings.Contains(got, "/") {
		t.Errorf("expected platform substring '<os>/<arch>' in %q", got)
	}
}

func TestShortCommit(t *testing.T) {
	t.Parallel()

	cases := []struct{ in, want string }{
		{"", ""},
		{"abc", "abc"},
		{"abcdefg", "abcdefg"},
		{"abcdefgh", "abcdefg"},
		{"0123456789abcdef", "0123456"},
	}
	for _, tc := range cases {
		if got := shortCommit(tc.in); got != tc.want {
			t.Errorf("shortCommit(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
