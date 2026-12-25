package knowledge

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// The directory's caps (MaxKnowledgeDirBytes and those beside it), as ReadDir
// holds a read to them and dirRoom a write.

// dirBatch is how many entries of the directory are listed at a time.
const dirBatch = 256

// eachRowFile hands fn the name of each file of root/Dir that ReadDir reads,
// in no order, until fn returns an error, which is returned. The entries are
// listed dirBatch at a time and never held together: a clone says how many
// there are.
func eachRowFile(root string, fn func(name string) error) error {
	d, err := regfile.OpenDir(filepath.Join(root, Dir))
	if err != nil {
		return err
	}
	defer d.Close() //nolint:errcheck // read only
	for {
		es, err := d.ReadDir(dirBatch)
		for _, e := range es {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			if err := fn(e.Name()); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// dirUse is what files take of the directory's caps: how many they are, their
// bytes, their '{' and the elements of their lists.
type dirUse struct {
	files           int
	bytes           int64
	objects, values int
}

// useOf is what one file of the text b takes.
func useOf(b []byte) dirUse {
	return dirUse{files: 1, bytes: int64(len(b)), objects: bytes.Count(b, []byte("{")), values: listValues(b)}
}

func (u *dirUse) add(v dirUse) {
	u.files, u.bytes = u.files+v.files, u.bytes+v.bytes
	u.objects, u.values = u.objects+v.objects, u.values+v.values
}

func (u dirUse) over() error { return u.past(dirUse{}) }

// past is the refusal of a directory that holds u where it held was: a cap that
// u is over, and further over than was. nil for none.
func (u dirUse) past(was dirUse) error {
	switch {
	case u.files > MaxKnowledgeDirFiles && u.files > was.files:
		return errDirFiles(u.files)
	case u.bytes > MaxKnowledgeDirBytes && u.bytes > was.bytes:
		return fmt.Errorf("knowledge: the files of %s: %w", Dir, &regfile.OverCapError{Size: u.bytes, Max: MaxKnowledgeDirBytes})
	case u.objects > MaxKnowledgeDirValues && u.objects > was.objects, u.values > MaxKnowledgeDirValues && u.values > was.values:
		return fmt.Errorf("knowledge: the files of %s hold more than %d objects or list elements: %w", Dir, MaxKnowledgeDirValues, regfile.ErrOverCap)
	}
	return nil
}

func errDirFiles(n int) error {
	return fmt.Errorf("knowledge: %s would hold %d files, over the %d file cap: %w", Dir, n, MaxKnowledgeDirFiles, regfile.ErrOverCap)
}

// listValues counts the elements past the first of every list in the JSON text
// b: the commas outside a string whose innermost bracket is a list's. b is not
// yet known to be JSON; where it is not, the decode refuses it before it makes
// anything of it, whatever is counted here.
func listValues(b []byte) int {
	n := 0
	var lists []bool // for each bracket open, whether it is a list's
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '"':
			for i++; i < len(b) && b[i] != '"'; i++ {
				if b[i] == '\\' {
					i++
				}
			}
		case '[', '{':
			lists = append(lists, b[i] == '[')
		case ']', '}':
			if len(lists) > 0 {
				lists = lists[:len(lists)-1]
			}
		case ',':
			if len(lists) > 0 && lists[len(lists)-1] {
				n++
			}
		}
	}
	return n
}

// dirRoom refuses to write texts, each a file of root/Dir by its name, where
// they would take the directory past the caps ReadDir reads it under. The cap
// of a file alone is the write's (putRows). The files they replace are not
// counted, and a directory that is over a cap already takes any write that
// leaves it no further over, so it can be brought back under. A directory that
// does not list is no refusal: the write says why.
func dirRoom(root string, texts map[string][]byte) error {
	var was, will dirUse
	for _, b := range texts {
		will.add(useOf(b))
	}
	if err := eachRowFile(root, func(name string) error {
		u := fileUse(filepath.Join(root, Dir, name))
		if was.add(u); texts[name] == nil {
			will.add(u)
		}
		return nil
	}); err != nil {
		return nil
	}
	return will.past(was)
}

// fileUse is what the file at path takes. One that ReadDir would refuse for
// itself is counted by its size alone.
func fileUse(path string) dirUse {
	if b, err := regfile.ReadCapped(path, MaxKnowledgeFileBytes); err == nil {
		return useOf(b)
	}
	u := dirUse{files: 1}
	if info, err := os.Stat(path); err == nil {
		u.bytes = info.Size()
	}
	return u
}
