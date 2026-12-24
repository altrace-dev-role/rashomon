package store

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// createAttempts bounds how often a file made once is read and, where nothing
// is there, made: a file that is there at each create and gone at each read
// is one something keeps removing, and is refused rather than chased.
const createAttempts = 3

// ErrNoKey is a store whose install.json is there and whose install.key is
// not. OpenExisting refuses it: every digest in the store is keyed under the
// key that is gone, so one made in its place would match none of them.
var ErrNoKey = errors.New("store: " + FileInstallKey + " is missing, so what this store recorded cannot be matched")

// keyFile is a file that holds one key of n random bytes, made once and never
// rewritten: as they are where raw, else in hex with a newline.
type keyFile struct {
	path string
	n    int
	raw  bool
}

// installKey is the install key's file under root.
func installKey(root string) keyFile {
	return keyFile{path: filepath.Join(root, FileInstallKey), n: keyLen}
}

// SecretKey is the n raw random bytes at path, made there (0600) only where
// nothing is. A file that is there and does not read as such a key is an
// error and is left as it is: what it signed would check under no other key,
// so a read that failed once must not cost it.
func SecretKey(path string, n int) ([]byte, error) {
	return keyFile{path: path, n: n, raw: true}.loadOrCreate()
}

// loadOrCreate is the key at k, made where nothing is there. Where another
// process makes it first, that one's key is the key, and this one's was never
// linked and is discarded.
func (k keyFile) loadOrCreate() ([]byte, error) {
	for range createAttempts {
		key, err := k.load()
		if !errors.Is(err, fs.ErrNotExist) {
			return key, err
		}
		key = make([]byte, k.n)
		if _, err := rand.Read(key); err != nil {
			return nil, err
		}
		content := key
		if !k.raw {
			content = []byte(hex.EncodeToString(key) + "\n")
		}
		if err := createExclusive(k.path, content); err == nil {
			return key, nil
		} else if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("store: %s is removed as often as it is made", filepath.Base(k.path))
}

// load is the key at k and never makes one: a missing file is the read's own
// error, matching fs.ErrNotExist. A link is refused (regfile.ReadNoLink), so
// the key is never one a link was pointed at. A file that is short is waited
// on as settleAttempts says.
func (k keyFile) load() ([]byte, error) {
	for attempt := 0; ; attempt++ {
		b, err := regfile.ReadNoLink(k.path, maxKeyFileBytes)
		if err != nil {
			return nil, err
		}
		key := b
		if !k.raw {
			key, err = hex.DecodeString(strings.TrimSpace(string(b)))
		}
		switch {
		case err == nil && len(key) == k.n:
			return key, nil
		case attempt < settleAttempts:
			time.Sleep(settleDelay)
		case k.raw:
			return nil, fmt.Errorf("store: %s does not hold a %d-byte key, so it was left as it is; remove it and a new one is made, which checks nothing the old one signed", k.path, k.n)
		default:
			return nil, errors.New("store: install key is malformed")
		}
	}
}
