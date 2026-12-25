package baseline

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// MaxGitFileBytes is the most this package reads of each git file it
// reads: the .git pointer file, commondir and config. It bounds a file git
// or a person writes, not a size measured from one. Git sets no limit on a
// config, and crossing the cap is a hard failure, so the cap sits far above
// a working file. A file over it is refused, never read in part: a config
// cut short could lose the origin's line and give another id.
const MaxGitFileBytes = 1 << 20

// ErrNotRepository is GitDirsErr's error when root is no repository: no
// .git, or a .git file that is no gitdir: pointer. RepoID's path form and
// headCommit's C1 are for it alone, never for a refused read.
var ErrNotRepository = errors.New("not a git repository")

// ErrGitPointer is what GitDirsErr's error matches for a .git or commondir
// file that names a place git would not have written (networkPath,
// climbsAstray).
var ErrGitPointer = errors.New("names a place git does not keep a repository")

// RepoID is the repository's identity across machines and checkouts (HD11,
// PLAN B2): the normalized url (NormalizeOrigin) of the git remote named
// origin, read from the config of root's repository (Key) without running
// git (H-17). Without such a remote, with one whose url NormalizeOrigin
// refuses (an @ after its host part, or a relative local path, which names
// another repository from each directory it is read in), or outside any
// repository, it is path:
// and the sha256 of the project key, and ephemeral is true: rows written
// under it are re-keyed when the repository gains an origin (an aliases
// entry, PLAN B2). The root-commit form the plan names for a repository
// with commits and no remote is not produced: the root commit sits behind
// packed objects this program does not read, and a form that changed when
// git packed them would be no identity. "" is "", ephemeral. A git file
// that is there and refused (RepoIDErr's error: not a regular file, over
// MaxGitFileBytes, or a read that failed) is "", ephemeral too: no id,
// never the path form, which would key the repository's rows apart from
// its origin's. The hook path reads "" as nothing to capture.
func RepoID(root string) (rid string, ephemeral bool) {
	rid, ephemeral, err := RepoIDErr(root)
	if err != nil {
		return "", true
	}
	return rid, ephemeral
}

// RepoIDErr is RepoID with a refused git read as its error, naming the file
// (GitDirsErr, and the config read through the same cap), for a caller off
// the hook path that fails loud rather than key anything under no id: graph
// index and graph knowledge import.
func RepoIDErr(root string) (rid string, ephemeral bool, err error) {
	if root == "" {
		return "", true, nil
	}
	return repoIDOfKey(Key(root))
}

// RepoIDOfKey is RepoID for a caller that holds root's project key already,
// Key(root) as it read it: the same id, with no second resolve of the root's
// links and no second walk up for its .git. The prompt path reads the key
// once (D204) and names the lesson ledger by this id, where the walk made
// twice was most of the read. key must be a Key's result: a directory that
// is not one is read as the repository at that directory, not the one above
// it. "" is "", ephemeral, as RepoID's.
func RepoIDOfKey(key string) (rid string, ephemeral bool) {
	if key == "" {
		return "", true
	}
	rid, ephemeral, err := repoIDOfKey(key)
	if err != nil {
		return "", true
	}
	return rid, ephemeral
}

// OriginIsLocal reports whether root's raw remote.origin.url names a local
// path (a file: URL, an absolute POSIX path, or a Windows drive-letter path).
// Checked before NormalizeOrigin rewrites drive letters and file://localhost.
func OriginIsLocal(root string) bool {
	if root == "" {
		return false
	}
	raw, ok, err := originURL(Key(root))
	if err != nil || !ok {
		return false
	}
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(s), "file:") || strings.HasPrefix(s, "/") {
		return true
	}
	return len(s) >= 3 && (s[0] >= 'A' && s[0] <= 'Z' || s[0] >= 'a' && s[0] <= 'z') && s[1] == ':' && (s[2] == '/' || s[2] == '\\')
}

// repoIDOfKey is RepoIDErr over key, the project key of its root.
func repoIDOfKey(key string) (rid string, ephemeral bool, err error) {
	url, ok, err := originURL(key)
	if err != nil {
		return "", true, err
	}
	if ok {
		if n := NormalizeOrigin(url); n != "" {
			return n, false, nil
		}
	}
	sum := sha256.Sum256([]byte(key))
	return "path:" + hex.EncodeToString(sum[:]), true, nil
}

// GitDirs is the git directory of the repository at root and its common
// directory, found without running git (H-17): the .git directory itself,
// or for a worktree the directory its .git file points to (gitdir: path,
// relative to root or absolute) and the one that directory's commondir
// file names (relative to the git directory or absolute), the git
// directory again when there is no commondir file. HEAD is read from the
// git directory; config, the branch refs and packed-refs from the common
// one, which is where git keeps them for every worktree. false with no
// .git, a .git file that is no pointer, or a refused read (GitDirsErr).
func GitDirs(root string) (gitDir, commonDir string, ok bool) {
	gitDir, commonDir, err := GitDirsErr(root)
	return gitDir, commonDir, err == nil
}

// GitDirsErr is GitDirs with its reason. ErrNotRepository is no .git, or a
// .git file that is no pointer: GitDirs' false before reads were refused.
// Any other error is a refusal naming the file: a .git that cannot be
// stat'd, or a pointer or commondir file that is not a regular file (a
// named pipe is refused at once, never waited on), is over MaxGitFileBytes,
// or cannot be read. Only a commondir that is absent (absent: not found,
// or a path through a regular file) gives the git directory as the common
// one. A refused commondir is never that fall back, which would read the
// worktree's own config, another file.
//
// What either file names is refused too where it is a network share
// (ErrGitPointer: opening one signs in to the host it names, and both files
// come with a clone), and where a relative gitdir: climbs out of root to what
// is no git directory by its name (climbsAstray).
func GitDirsErr(root string) (gitDir, commonDir string, err error) {
	if root == "" {
		return "", "", ErrNotRepository
	}
	dir := filepath.Join(root, ".git")
	st, err := os.Stat(dir)
	switch {
	case absent(err):
		return "", "", ErrNotRepository
	case err != nil:
		return "", "", err
	}
	if !st.IsDir() {
		b, err := readGitFile(dir)
		if err != nil {
			return "", "", err
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
		if !ok {
			return "", "", ErrNotRepository
		}
		if networkPath(rest) || climbsAstray(rest) {
			return "", "", fmt.Errorf("%s: %w", dir, ErrGitPointer)
		}
		dir = rest
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
	}
	common := dir
	switch b, err := readGitFile(filepath.Join(dir, "commondir")); {
	case err == nil:
		common = strings.TrimSpace(string(b))
		if networkPath(common) {
			return "", "", fmt.Errorf("%s: %w", filepath.Join(dir, "commondir"), ErrGitPointer)
		}
		if !filepath.IsAbs(common) {
			common = filepath.Join(dir, common)
		}
	case !absent(err):
		return "", "", err
	}
	return dir, common, nil
}

// IsCheckout reports whether dir is the root of a work tree as KeyOf reads
// one: its .git marks it (gitEntry). KeyOf answers with a directory whether
// or not it is one, so a caller that must know asks here.
func IsCheckout(dir string) bool { return gitEntry(filepath.Join(dir, ".git")) }

// gitEntry reports whether p, a directory's .git, marks the root of a work
// tree as KeyOf reads one: a directory (a link to one too, as git follows
// it), or a regular file that is a gitdir: pointer naming something, a
// worktree's or a submodule's, the form GitDirsErr reads. An empty file, one
// with other words, and one that cannot be read (readGitFile's refusals) mark
// nothing: `touch sub/.git` would otherwise make sub a project of its own,
// with its own baseline, index and walk, and every file outside it no part
// of the session's project. Where the pointer leads is not read here; a
// pointer git would not follow still roots the key, as it did, and the
// readers of the repository refuse it (GitDirsErr).
//
// Cost: the one Lstat the walk made per directory; the read is made only for
// a .git that is a file, once, at the root it marks.
func gitEntry(p string) bool {
	st, err := os.Lstat(p)
	if err == nil && st.Mode()&fs.ModeSymlink != 0 {
		st, err = os.Stat(p)
	}
	switch {
	case err != nil:
		return false
	case st.IsDir():
		return true
	case !st.Mode().IsRegular():
		return false
	}
	b, err := readGitFile(p)
	if err != nil {
		return false
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
	return ok && strings.TrimSpace(rest) != ""
}

// networkPath reports a path that names a host on Windows, a UNC or a device
// path: two separators first, in either spelling. Git writes none on any
// platform, so it is refused on every one.
func networkPath(p string) bool {
	return len(p) > 1 && strings.ContainsRune(`/\`, rune(p[0])) && strings.ContainsRune(`/\`, rune(p[1]))
}

// climbsAstray reports a relative pointer that leaves the directory its .git
// file is in for a place that is no git directory's by its name. Git writes
// two that leave it: a submodule's (../.git/modules/x) and a worktree's with
// relative paths (../main/.git/worktrees/x, or worktrees/x of a bare
// repository of any name). Each has an element that says so.
func climbsAstray(p string) bool {
	p = filepath.ToSlash(p)
	if filepath.IsAbs(p) || filepath.IsLocal(filepath.FromSlash(p)) {
		return false
	}
	for e := range strings.SplitSeq(path.Clean(p), "/") {
		if strings.HasSuffix(e, ".git") || e == "worktrees" || e == "modules" {
			return false
		}
	}
	return true
}

// absent reports an error that says the path names no file: not found, or
// (ENOTDIR, on unix) a path through a regular file, which windows reports
// as not found. A pointer to a missing or plain-file git directory is so no
// repository git would read, and RepoID gives it the path form, as before
// reads were refused (TestRepoID_APathThroughAFileIsAbsent).
func absent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// readGitFile is the file at p, opened through regfile.Open (a named pipe,
// a socket, a device or a directory is refused at once, never waited on)
// and read up to MaxGitFileBytes; a file over the cap is an error naming it
// and the cap, never read in part. A missing file is the open's own error.
func readGitFile(p string) ([]byte, error) {
	f, err := regfile.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxGitFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxGitFileBytes {
		return nil, fmt.Errorf("%s: over %d bytes", p, MaxGitFileBytes)
	}
	return b, nil
}

// originURL is the url of the remote named origin in the config of the
// repository at key (GitDirsErr's common directory); false with no
// repository, no config or no such remote; an error for a refused read of
// the pointer, commondir or config (readGitFile). The config is read as git
// reads it (configValueCut), and include and includeIf directives are not
// followed. false too when an unquoted ; or # comment cut from the url's own
// line or lines held an @ (configValueCut): a hand-written url whose user
// name or password holds that byte is cut there by git, and the part kept
// would put the secret's first bytes in the id, out of NormalizeOrigin's
// reach, since the @ it looks for went with the comment.
func originURL(key string) (string, bool, error) {
	_, common, err := GitDirsErr(key)
	switch {
	case errors.Is(err, ErrNotRepository):
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	b, err := readGitFile(filepath.Join(common, "config"))
	switch {
	case absent(err):
		return "", false, nil
	case err != nil:
		return "", false, err
	}
	url, cutAt, ok := configValueCut(string(b), "remote.origin.url")
	if cutAt {
		return "", false, nil
	}
	return url, ok, nil
}

// NormalizeOrigin is url as a repository id (PLAN B2): the scheme and any
// user name and password dropped, the host lowercased, a port that is empty
// or its scheme's default dropped (dropDefaultPort), an scp-like
// destination ([user@]host:path) read as host/path, a query, a fragment, a
// trailing slash and a trailing .git dropped, the path's case kept. A url
// with no host (file:///x, an absolute local path) is that path. "" is "",
// and so is a relative local path (../x, ./x, x): it names another
// repository from each directory it is read in, so it is no id, and two
// checkouts of one repository by a relative url get two ids, a split
// rather than a merge of two repositories. So is a url with an @ after its
// host part, looked for in the whole url before
// the query is cut: after the first /, ? or # past a scheme's ://, after
// the first colon of an scp-like destination, anywhere in a url of neither
// form. Such an @ may end a user name or password holding that delimiter,
// which would otherwise be read as the host or the path. So the result
// never holds an @, and in the two host forms no byte from before the url's
// last @ (TestNormalizeOrigin_KeepsNoUserPart). A url read from a config
// whose cut comment held the @ never reaches it (originURL).
func NormalizeOrigin(url string) string {
	whole := strings.TrimSpace(url)
	s := whole
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	var scheme, host, path string
	switch i := strings.Index(s, "://"); {
	case i >= 0:
		if end := strings.IndexAny(whole[i+3:], "/?#"); end >= 0 && strings.Contains(whole[i+3+end:], "@") {
			return ""
		}
		scheme = strings.ToLower(s[:i])
		host, path, _ = strings.Cut(s[i+3:], "/")
	case strings.Contains(s, ":") && !strings.Contains(s[:strings.Index(s, ":")], "/"):
		if strings.Contains(whole[strings.Index(s, ":")+1:], "@") {
			return ""
		}
		host, path, _ = strings.Cut(s, ":")
	default:
		if strings.Contains(whole, "@") || !strings.HasPrefix(s, "/") {
			return ""
		}
		return trimRepo(s)
	}
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	host, path = dropDefaultPort(strings.ToLower(host), scheme), trimRepo(path)
	switch {
	case host == "" && path == "":
		return ""
	case host == "":
		return "/" + path
	}
	return host + "/" + path
}

// defaultPort is the port each scheme git fetches over uses when a url
// names none: ssh and its aliases git+ssh and ssh+git, git, http, https,
// ftp and ftps; ok is false for any other scheme. It is a switch and not a
// package-level map: a map is built when its package initializes, in every
// process that links it, and process init has a byte budget
// (TestRES2_InitBudget) that this lookup has no need to spend.
func defaultPort(scheme string) (port uint64, ok bool) {
	switch scheme {
	case "ssh", "git+ssh", "ssh+git":
		return 22, true
	case "git":
		return 9418, true
	case "http":
		return 80, true
	case "https":
		return 443, true
	case "ftp":
		return 21, true
	case "ftps":
		return 990, true
	}
	return 0, false
}

// dropDefaultPort is host without its port when the port is empty, or is
// scheme's default (defaultPort) read as a number (RFC 3986, section
// 6.2.3): such a url names the same server as one with no port. Any other
// port stays, and so does every port of a scheme without a default. The
// port follows the host's last colon, and in a bracketed IPv6 host only a
// colon past the closing bracket.
func dropDefaultPort(host, scheme string) string {
	i := strings.LastIndex(host, ":")
	if i < 0 || i < strings.LastIndex(host, "]") {
		return host
	}
	if port := host[i+1:]; port != "" {
		def, ok := defaultPort(scheme)
		if n, err := strconv.ParseUint(port, 10, 16); !ok || err != nil || n != def {
			return host
		}
	}
	return host[:i]
}

// trimRepo drops a trailing slash and a trailing .git from a repository path.
func trimRepo(p string) string {
	p = strings.TrimRight(p, "/")
	return strings.TrimRight(strings.TrimSuffix(p, ".git"), "/")
}
