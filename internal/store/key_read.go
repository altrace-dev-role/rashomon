package store

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// maxKeyFileBytes caps ReadKey's read of install.key. The file is keyLen
// bytes in hex and a newline, 65 bytes, so one over 1 KiB is not a file
// this package wrote.
const maxKeyFileBytes = 1 << 10

// ReadKey is the install key under root, read and never made (card
// REQLINE2, K1): the file loadOrCreateKey writes, keyLen bytes in hex. It
// opens no store, creates no file or directory and changes no mode, so a
// caller that must make nothing, the brief, can derive the digests the Stop
// keyed its records with. A missing file, one over maxKeyFileBytes, and one
// that is not keyLen bytes in hex are errors. Unlike loadOrCreateKey it does
// not wait out a key another process is still writing: its caller reads
// that once as no key.
func ReadKey(root string) ([]byte, error) {
	f, err := os.Open(filepath.Join(root, FileInstallKey))
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	// One byte past the cap, so that a file over it is seen to be.
	b, err := io.ReadAll(io.LimitReader(f, maxKeyFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxKeyFileBytes {
		return nil, fmt.Errorf("store: install key is over its %d-byte cap", maxKeyFileBytes)
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(key) != keyLen {
		return nil, errors.New("store: install key is malformed")
	}
	return key, nil
}
