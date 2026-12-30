package tools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewRootAbs(t *testing.T) {
	root, err := NewRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(root.Dir()) {
		t.Errorf("Dir() = %q, want an absolute path", root.Dir())
	}
}

// TestRootResolve uses a temp directory tree:
//
//	base/
//	  app/    <- the root
//	    sub/
//	  app2/   <- a sibling whose name starts with the root's name
func TestRootResolve(t *testing.T) {
	base := t.TempDir()
	appDir := filepath.Join(base, "app")
	if err := os.MkdirAll(filepath.Join(appDir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	siblingDir := filepath.Join(base, "app2")

	root, err := NewRoot(appDir)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		in      string
		want    string // expected absolute path; ignored when wantErr is true
		wantErr bool
	}{
		{"relative file", "main.go", filepath.Join(appDir, "main.go"), false},
		{"nested relative", "sub/file.go", filepath.Join(appDir, "sub", "file.go"), false},
		{"file that does not exist yet", "new.txt", filepath.Join(appDir, "new.txt"), false},
		{"dot is the root itself", ".", appDir, false},
		{"dotdot that stays inside", "sub/../main.go", filepath.Join(appDir, "main.go"), false},
		{"surrounding spaces are trimmed", "  sub  ", filepath.Join(appDir, "sub"), false},
		{"absolute path inside root", filepath.Join(appDir, "sub", "a.go"), filepath.Join(appDir, "sub", "a.go"), false},

		{"empty", "", "", true},
		{"only spaces", "   ", "", true},
		{"escapes with dotdot", "../secret", "", true},
		{"escapes in the middle", "sub/../../secret", "", true},
		{"absolute outside", filepath.Join(base, "elsewhere"), "", true},
		{"sibling sharing a name prefix", siblingDir, "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := root.Resolve(tc.in)

			if tc.wantErr {
				if err == nil {
					t.Fatalf("Resolve(%q) = %q, want an error", tc.in, got)
				}
				if !strings.Contains(err.Error(), "required") &&
					!strings.Contains(err.Error(), "outside the working directory") {
					t.Errorf("error %q does not explain why the path was rejected", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("Resolve(%q) returned an error: %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("Resolve(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
