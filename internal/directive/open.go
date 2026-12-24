package directive

import (
	"errors"
	"io"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// openCapped opens the transcript at path for one forward read of capBytes
// at most. Only a regular file is opened, and without waiting: a named pipe
// at the path held os.Open until a writer came, and a device such as
// /dev/zero reports a size of 0, so it passed the size check and was read
// without end -- either held the hook that asked (W8-A4). A file over
// capBytes at the open is ErrTooLarge, and so is the read that would pass
// capBytes in a file that grew after it: the size is a snapshot, the cap is
// not. What is not a regular file is regfile's refusal, matching
// regfile.ErrNotRegular.
func openCapped(path string, capBytes int64) (io.ReadCloser, error) {
	rc, err := regfile.OpenCapped(path, capBytes)
	if err != nil {
		return nil, tooLarge(err)
	}
	return capped{rc}, nil
}

// capped is openCapped's reader: regfile's capped reader, its refusal over
// the cap read as ErrTooLarge.
type capped struct{ io.ReadCloser }

func (c capped) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	return n, tooLarge(err)
}

// tooLarge is err, or ErrTooLarge for regfile's refusal over a cap, so a
// caller's errors.Is and == on ErrTooLarge hold as they did.
func tooLarge(err error) error {
	if errors.Is(err, regfile.ErrOverCap) {
		return ErrTooLarge
	}
	return err
}
