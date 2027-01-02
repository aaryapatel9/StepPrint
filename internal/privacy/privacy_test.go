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
		name, body, want, wantGap string
	}{
		{"id_ed25519_work", "sample", "", "sensitive file"},
		{"id_ed25519_work.pub", "sample", "sample", ""},
		{"id_rsa_work", "sample", "", "sensitive file"},
		{"id_rsa.pub", "sample", "sample", ""},
		{"id_ecdsa", "sample", "", "sensitive file"},
		{"id_ecdsa_work", "sample", "", "sensitive file"},
		{"id_ecdsa.pub", "sample", "sample", ""},
		{"id_dsa", "sample", "", "sensitive file"},
		{"id_dsa_work", "sample", "", "sensitive file"},
		{"id_dsa.pub", "sample", "sample", ""},
		{".pypirc", "sample", "", "sensitive file"},
		{"docs.pypirc", "sample", "sample", ""},
		{".pgpass", "sample", "", "sensitive file"},
		{".htpasswd", "sample", "", "sensitive file"},
		{"cert.p12", "sample", "", "sensitive file"},
		{"cert.pfx", "sample", "", "sensitive file"},
		{"trust.jks", "sample", "", "sensitive file"},
		{"app.keystore", "sample", "", "sensitive file"},
		{"credentials.json", "sample", "", "sensitive file"},
		{"CREDENTIALS.JSON", "sample", "", "sensitive file"},
		{"example", "hello\nsk-abcdefgh1234", "hello\n[REDACTED]", ""},
		{".env.local", "unstructured", "", "sensitive file"},
		{".npmrc", "sample", "", "sensitive file"},
		{".netrc", "sample", "", "sensitive file"},
		{"id_ed25519", "sample", "", "sensitive file"},
		{"example.pem", "sample", "", "sensitive file"},
		{"id_ed25519.pub", "sample", "sample", ""},
		{"binary", "abc\x00", "", "binary file"},
		{"large", strings.Repeat("x", MaxSnapshotBytes+1), "", "snapshot too large"},
	} {
		file := filepath.Join(dir, tc.name)
		if err := os.WriteFile(file, []byte(tc.body), 0600); err != nil {
			t.Fatal(err)
		}
		content, hash, gap := r.Snapshot(file)
		if content != tc.want || gap != tc.wantGap {
			t.Errorf("%s: got content length %d, gap %q, want length %d, gap %q", tc.name, len(content), gap, len(tc.want), tc.wantGap)
		}
		if wantHash := tc.wantGap == ""; (hash != "") != wantHash {
			t.Errorf("%s: hash present = %t, want %t", tc.name, hash != "", wantHash)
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
