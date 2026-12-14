//go:build unix

package shim

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSocketPath(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())

	short := t.TempDir()
	if got, err := SocketPath(short); err != nil || got != filepath.Join(short, SocketFile) {
		t.Fatalf("short dir: %q, %v", got, err)
	}

	long := filepath.Join(t.TempDir(), strings.Repeat("d", 120))
	got, err := SocketPath(long)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > maxSocketPath || !strings.HasPrefix(got, os.TempDir()) {
		t.Fatalf("long dir: %q", got)
	}
	if again, _ := SocketPath(long); again != got {
		t.Fatalf("not stable: %q then %q", got, again)
	}
	if other, _ := SocketPath(long + "x"); other == got {
		t.Fatal("different dirs share a socket")
	}

	// A per-user dir that others can open is refused.
	base := filepath.Dir(got)
	if err := os.Chmod(base, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := SocketPath(long); err == nil {
		t.Fatal("accepted a group/world-readable socket dir")
	}
}
