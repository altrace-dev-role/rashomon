package platform

// The names buildcfg.go reads a build by, as the go tool lists them
// (internal/syslist). They are switches, so nothing is built at init.

// isOS reports a GOOS a file name's suffix can carry (syslist KnownOS).
func isOS(s string) bool {
	switch s {
	case "aix", "android", "darwin", "dragonfly", "freebsd", "hurd", "illumos", "ios", "js", "linux", "nacl",
		"netbsd", "openbsd", "plan9", "solaris", "wasip1", "windows", "zos":
		return true
	}
	return false
}

// isUnix reports a GOOS the unix tag stands for (syslist UnixOS).
func isUnix(s string) bool {
	switch s {
	case "aix", "android", "darwin", "dragonfly", "freebsd", "hurd", "illumos", "ios", "linux",
		"netbsd", "openbsd", "solaris":
		return true
	}
	return false
}

// isArch reports a GOARCH a file name's suffix can carry (syslist KnownArch).
func isArch(s string) bool {
	switch s {
	case "386", "amd64", "amd64p32", "arm", "armbe", "arm64", "arm64be", "loong64", "mips", "mipsle", "mips64",
		"mips64le", "mips64p32", "mips64p32le", "ppc", "ppc64", "ppc64le", "riscv", "riscv64", "s390", "s390x",
		"sparc", "sparc64", "wasm":
		return true
	}
	return false
}
