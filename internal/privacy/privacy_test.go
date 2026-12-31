package privacy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMask(t *testing.T) {
	r, err := New([]string{`customer-\d+`})
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		"export API_KEY=samplevalue", `{"password":"sample value"}`,
		"Authorization: Bearer samplevalue", "ghp_samplevalue",
		"-----BEGIN RSA PRIVATE KEY-----\nsamplevalue\n-----END RSA PRIVATE KEY-----",
		"https://user:samplevalue@example.org", "customer-123",
	} {
		got := r.Mask(input)
		if strings.Contains(got, "sample") || strings.Contains(got, "123") || !strings.Contains(got, "[REDACTED]") {
			t.Errorf("failed to mask %q", input)
		}
	}
	if _, err := New([]string{"["}); err == nil {
		t.Error("accepted malformed rule")
	}
}

func TestSnapshot(t *testing.T) {
	r, err := New(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "example")
	if s, _, gap := r.Snapshot(path); s != "" || gap != "" {
		t.Fatal("expected absent file")
	}
	for _, tc := range []struct {
		name, body, want string
		blocked          bool
	}{
		{"example", "hello\nsk-abcdefgh1234", "hello\n[REDACTED]", false},
		{".env.local", "unstructured", "", true},
		{"binary", "abc\x00", "", true},
		{"large", strings.Repeat("x", MaxSnapshotBytes+1), "", true},
	} {
		file := filepath.Join(dir, tc.name)
		if err := os.WriteFile(file, []byte(tc.body), 0600); err != nil {
			t.Fatal(err)
		}
		if s, _, gap := r.Snapshot(file); s != tc.want || (gap != "") != tc.blocked {
			t.Errorf("%s unexpected snapshot length %d gap %q", tc.name, len(s), gap)
		}
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err == nil {
		if s, _, gap := r.Snapshot(link); s != "" || gap == "" {
			t.Error("followed symlink")
		}
	}
}
func TestOverlappingRules(t *testing.T) {
	r, err := New([]string{"account=sk-[A-Z]+:private"})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Mask("account=sk-ABCDEFGH:private"); got != "[REDACTED]" {
		t.Fatal("partial custom secret persisted")
	}
}
