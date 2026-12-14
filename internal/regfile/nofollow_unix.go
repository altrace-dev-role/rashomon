//go:build unix

package regfile

import "syscall"

// oNoFollow is ReadNoLink's extra open flag: the open of a link at the last
// name fails.
const oNoFollow = syscall.O_NOFOLLOW
