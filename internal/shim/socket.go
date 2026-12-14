package shim

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

// maxSocketPath is the longest unix socket path that works everywhere:
// sun_path is 108 bytes on Linux and 104 on macOS and the BSDs.
const maxSocketPath = 100

// SocketPath returns the shim's socket for a state directory. It is in
// the state directory unless that path is too long for a socket address,
// in which case it goes in a private per-user directory under the system
// temp dir, named after a hash of the state directory.
func SocketPath(dir string) (string, error) {
	sock := filepath.Join(dir, SocketFile)
	if len(sock) <= maxSocketPath {
		return sock, nil
	}
	base := filepath.Join(os.TempDir(), fmt.Sprintf("hxe-%d", os.Getuid()))
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	if err := privateDir(base); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(abs))
	sock = filepath.Join(base, hex.EncodeToString(sum[:8])+".sock")
	if len(sock) > maxSocketPath {
		return "", fmt.Errorf("socket path %s is too long; set TMPDIR to a shorter directory", sock)
	}
	return sock, nil
}
