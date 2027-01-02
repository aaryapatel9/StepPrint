// Package privacy masks sensitive strings before they reach session storage.
package privacy

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const MaxSnapshotBytes = 1 << 20

type Redactor struct {
	rules []*regexp.Regexp
}

var defaults = []string{
	`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY-----|$)`,
	`(?i)\b(?:bearer|basic)[ \t]+[a-z0-9._~+/=-]+`,
	`(?i)\b[[:alnum:]_-]*(?:api[_-]?key|password|passwd|secret|token|authorization|access[_-]?key|private[_-]?key)["']?[ \t]*(?:=|:|[ \t])[ \t]*(?:"(?:\\.|[^"\\])*"|'[^']*'|[^\s,;&]+)`,
	`(?:sk-|rk_live_|sk_live_|sk_test_|github_pat_|gh[pousr]_|glpat-|xox[baprs]-|AIza|hf_)[a-zA-Z0-9_-]{8,}`,
	`(?:AKIA|ASIA)[A-Z0-9]{16}`,
	`[a-zA-Z0-9_-]{10,}\.[a-zA-Z0-9_-]{8,}\.[a-zA-Z0-9_-]{8,}`,
	`://[^/\s@]+:[^/\s@]+@`,
}

func New(patterns []string) (*Redactor, error) {
	r := &Redactor{}
	for i, pattern := range append(append([]string{}, defaults...), patterns...) {
		rule, err := regexp.Compile(pattern)
		if err != nil || rule.MatchString("") {
			return nil, fmt.Errorf("invalid or empty-matching redaction rule %d", i+1)
		}
		r.rules = append(r.rules, rule)
	}
	return r, nil
}

func (r *Redactor) Mask(s string) string {
	// Evaluate every pattern against the original input. Replacing a token
	// first could prevent a broader custom rule from masking its suffix.
	var masked []bool
	for _, rule := range r.rules {
		for _, span := range rule.FindAllStringIndex(s, -1) {
			if span[0] == span[1] {
				continue
			}
			if masked == nil {
				masked = make([]bool, len(s))
			}
			for i := span[0]; i < span[1]; i++ {
				masked[i] = true
			}
		}
	}
	if masked == nil {
		return s
	}
	var out strings.Builder
	for i, hidden := range masked {
		if !hidden {
			out.WriteByte(s[i])
		} else if i == 0 || !masked[i-1] {
			out.WriteString("[REDACTED]")
		}
	}
	return out.String()
}

// Snapshot reads one text file. A missing file represents creation or deletion.
func (r *Redactor) Snapshot(path string) (content, hash, gap string) {
	abs, err := filepath.Abs(path)
	if err != nil || path == "" {
		return "", "", "invalid path"
	}
	name := strings.ToLower(filepath.Base(abs))
	if isSensitiveFilename(name) {
		return "", "", "sensitive file"
	}
	var original fs.FileInfo
	for p := abs; ; p = filepath.Dir(p) {
		info, err := os.Lstat(p)
		if errors.Is(err, fs.ErrNotExist) {
			return "", "missing", ""
		}
		if err != nil {
			return "", "", "cannot inspect path"
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return "", "", "symlink skipped"
		}
		if p == abs {
			original = info
		}
		if p == filepath.Dir(p) {
			break
		}
	}
	if !original.Mode().IsRegular() {
		return "", "", "non-regular file"
	}
	if original.Size() > MaxSnapshotBytes {
		return "", "", "snapshot too large"
	}
	f, err := os.Open(abs)
	if err != nil {
		return "", "", "cannot open file"
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(original, info) {
		return "", "", "file changed during open"
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxSnapshotBytes+1))
	if err != nil || len(data) > MaxSnapshotBytes || int64(len(data)) != info.Size() {
		return "", "", "incomplete snapshot"
	}
	if !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
		return "", "", "binary file"
	}
	content = r.Mask(string(data))
	return content, fmt.Sprintf("%x", sha256.Sum256([]byte(content))), ""
}

func isSensitiveFilename(name string) bool {
	switch {
	case name == ".env", name == ".npmrc", name == ".netrc", name == "credentials", name == "credentials.json", name == ".pypirc", name == ".pgpass", name == ".htpasswd":
		return true
	case !strings.HasSuffix(name, ".pub") && (strings.HasPrefix(name, "id_rsa") || strings.HasPrefix(name, "id_ed25519") || strings.HasPrefix(name, "id_ecdsa") || strings.HasPrefix(name, "id_dsa")):
		return true
	case strings.HasPrefix(name, ".env."):
		return true
	case strings.HasSuffix(name, ".key"), strings.HasSuffix(name, ".p12"), strings.HasSuffix(name, ".pfx"), strings.HasSuffix(name, ".jks"), strings.HasSuffix(name, ".keystore"), strings.HasSuffix(name, ".pem"):
		return true
	default:
		return false
	}
}
