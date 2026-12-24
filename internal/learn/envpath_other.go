//go:build !unix

package learn

import "fmt"

// CheckEnvPathRender refuses every directory here: who can write to one is
// not in its mode bits on this system, so none can be shown to be safe.
func CheckEnvPathRender(varName, _, _ string) error {
	if sharedCache(varName) {
		return ErrSharedCache
	}
	return fmt.Errorf("%w: its permissions cannot be read on this system", errEnvPath)
}
