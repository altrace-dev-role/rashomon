package store

import (
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// maxKeyFileBytes caps ReadKey's read of install.key. The file is keyLen
// bytes in hex and a newline, 65 bytes, so one over 1 KiB is not a file
// this package wrote.
const maxKeyFileBytes = 1 << 10

// ReadKey is the install key under root, read and never made (card
// REQLINE2, K1): the file Open writes, keyLen bytes in hex. It
// opens no store, creates no file or directory and changes no mode, so a
// caller that must make nothing, the brief, can derive the digests the Stop
// keyed its records with. A missing file, one over maxKeyFileBytes, and one
// that is not keyLen bytes in hex are errors. Unlike keyFile.load it does
// not wait out a key another process is still writing: its caller reads
// that once as no key. The read is regfile.ReadCapped's: a named pipe or a
// device at the key's name is refused at the open and never waited on
// (regfile.ErrNotRegular), and a file over the cap is refused unread
// (regfile.ErrOverCap).
func ReadKey(root string) ([]byte, error) {
	b, err := regfile.ReadCapped(filepath.Join(root, FileInstallKey), maxKeyFileBytes)
	if err != nil {
		return nil, err
	}
	key, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(key) != keyLen {
		return nil, errors.New("store: install key is malformed")
	}
	return key, nil
}
