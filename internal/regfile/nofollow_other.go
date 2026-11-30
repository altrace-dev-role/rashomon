//go:build !unix

package regfile

// oNoFollow is 0 where the platform has no O_NOFOLLOW (the windows build):
// ReadNoLink's Lstat and its os.SameFile check stand alone there.
const oNoFollow = 0
