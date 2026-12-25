package knowledge

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/secretshape"
	"github.com/altrace-dev-role/rashomon/internal/steer/render/slot"
)

// A team pack is the file that carries the rules one person approved to the
// rest of a team (PF-HD7). A team-pack builder writes it and this
// file reads it, for `rashomon graph knowledge import` and, through
// internal/learn, for `rashomon learn import`: one verifier, so the two
// cannot disagree about which packs are good.
//
// The digest shows that a pack was not altered by accident. It is not a
// signature: whoever edits a pack can compute it again. So nothing in a pack
// is approved by being in one; its rows are held until a person trusts them.
const (
	// TeamPackFile is the base name a repository keeps its pack under.
	TeamPackFile = "team-pack.json"
	// MaxPackTTL is the longest an approval may last.
	MaxPackTTL = 90 * 24 * time.Hour
	// packSkew is how far ahead of this one the approving machine's clock may
	// be. It widens the upper bound alone: an expired pack gets no grace.
	packSkew = 5 * time.Minute
)

// teamPack is the file, its members in the producer's order: the digest is
// over the encoding, so the order is part of the format.
type teamPack struct {
	Schema    int            `json:"schema"`
	Repo      string         `json:"repo"`
	Tier      string         `json:"tier,omitempty"`
	ExpiresAt string         `json:"expires_at,omitempty"`
	Digest    string         `json:"digest"`
	Rows      []Row          `json:"rows"`
	Artifacts []packArtifact `json:"artifacts"`
}

type packArtifact struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

// IsTeamPack reports whether b has a team pack's shape: a JSON object with a
// numeric schema, a digest and rows. It says nothing of whether the pack is
// good. A pack of another schema is one too, so that ParseTeamPack refuses it
// and no other reader takes its rows.
func IsTeamPack(b []byte) bool {
	var p struct {
		Schema int             `json:"schema"`
		Digest string          `json:"digest"`
		Rows   json.RawMessage `json:"rows"`
	}
	return json.Unmarshal(b, &p) == nil && p.Schema != 0 && p.Digest != "" && p.Rows != nil
}

// ParseTeamPack is the rows of a pack that may be used at now, or the reason
// it may not; it never returns some of the rows. An error names a row by its
// place and quotes nothing from the file, which may hold a secret.
//
// It does not ask whose repository the pack is for: a caller that knows its own
// repository's id uses ParsePackFor.
func ParseTeamPack(b []byte, now time.Time) ([]Row, error) {
	p, err := parsePack(b, now)
	return p.Rows, err
}

// ParsePackFor is ParseTeamPack for the repository rid (baseline.RepoID): a
// pack of another repository is refused, but one of the organisation tier,
// which is for every repository of the organisation. A repository with no
// remote names itself by its path, or by nothing, and cannot be compared: its
// rows are held for a person like any other's.
func ParsePackFor(b []byte, now time.Time, rid string) ([]Row, error) {
	p, err := parsePack(b, now)
	if err != nil {
		return nil, err
	}
	named := rid != "" && !strings.HasPrefix(rid, "path:") && !strings.HasPrefix(rid, "/")
	if p.Tier != "organisation" && named && !strings.EqualFold(p.Repo, rid) {
		return nil, errors.New("team pack: it is another repository's, and its tier is not organisation")
	}
	return p.Rows, nil
}

// packRepo reports whether repo is host/owner/name, or the longer id of a
// repository in a nested group (host/group/subgroup/name), which
// baseline.NormalizeOrigin gives at any depth.
func packRepo(repo string) bool {
	parts := strings.Split(repo, "/")
	return len(parts) >= 3 && !slices.ContainsFunc(parts, func(s string) bool { return s == "" || s == "." || s == ".." })
}

func parsePack(b []byte, now time.Time) (teamPack, error) {
	var none, p teamPack
	if err := json.Unmarshal(b, &p); err != nil {
		return none, errors.New("team pack: the file is not JSON of the pack schema")
	}
	if p.Schema != Schema {
		return none, fmt.Errorf("team pack: schema %d, want %d", p.Schema, Schema)
	}
	if err := p.sealed(b); err != nil {
		return none, err
	}
	if err := p.current(now); err != nil {
		return none, err
	}
	switch p.Tier {
	case "", "repository", "organisation":
	default:
		return none, errors.New("team pack: the tier is neither repository nor organisation")
	}
	if !packRepo(p.Repo) {
		return none, errors.New("team pack: the repository is not named host/owner/name")
	}
	if secretshape.Secretish(p.Repo) {
		return none, fmt.Errorf("team pack: the repository name: %w", slot.ErrSecretShaped)
	}
	for i, r := range p.Rows {
		switch {
		case secretRow(r):
			return none, fmt.Errorf("team pack: row %d: %w", i+1, slot.ErrSecretShaped)
		case r.ID == "" || r.Schema != Schema:
			return none, fmt.Errorf("team pack: row %d has no id or another schema", i+1)
		case prefixes[r.Kind] == "":
			return none, fmt.Errorf("team pack: row %d is of no kind this build knows", i+1)
		case r.Status != StatusApproved:
			return none, fmt.Errorf("team pack: row %d is not approved", i+1)
		case i > 0 && p.Rows[i-1].ID >= r.ID:
			return none, fmt.Errorf("team pack: row %d repeats an id or is out of order", i+1)
		}
	}
	return p, nil
}

// sealed refuses a pack whose content is not what its digest covers. b must
// be p's own encoding but for white space: an unknown member, a repeated one,
// or one in another case is dropped or folded by the decode, so the digest
// alone would pass content it does not cover.
//
// Both encodings are json.Marshal's, which writes <, > and & as \u003c,
// \u003e and \u0026, because the producer's are. An encoder with
// SetEscapeHTML(false) would refuse every pack whose text holds one of them.
func (p teamPack) sealed(b []byte) error {
	want, err := json.Marshal(p)
	if err != nil {
		return err
	}
	var got bytes.Buffer
	if err := json.Compact(&got, b); err != nil || !bytes.Equal(got.Bytes(), want) {
		return errors.New("team pack: the file holds a member that is unknown, repeated, missing or out of order")
	}
	digest := p.Digest
	p.Digest = ""
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(body); digest != "sha256:"+hex.EncodeToString(sum[:]) {
		return errors.New("team pack: the digest does not match the content")
	}
	return nil
}

// current refuses a pack that names no expiry, has expired at now, expires
// later than an approval made by now could, or names another expiry than its
// rows do (rowsEnd): the digest is no signature, so expires_at alone would let
// an edited pack carry approvals that have ended.
func (p teamPack) current(now time.Time) error {
	if p.ExpiresAt == "" {
		return errors.New("team pack: it names no expires_at")
	}
	exp, err := time.Parse(time.RFC3339, p.ExpiresAt)
	switch {
	case err != nil:
		return errors.New("team pack: expires_at is not an RFC 3339 time")
	case now.After(exp):
		return fmt.Errorf("team pack: it expired at %s; ask for a new one", exp.UTC().Format(time.RFC3339))
	case exp.Sub(now) > MaxPackTTL+packSkew:
		return fmt.Errorf("team pack: it expires at %s, more than 90 days from now", exp.UTC().Format(time.RFC3339))
	}
	end, err := p.rowsEnd()
	if err != nil {
		return err
	}
	if len(p.Rows) > 0 && !exp.Equal(end) {
		return errors.New("team pack: expires_at is not the earliest invalid_at of its rows")
	}
	return nil
}

// rowsEnd is the earliest time a row's approval ends, zero for a pack of no
// rows. Each row says when, and one that also says when it began ends after
// that and within MaxPackTTL of it.
func (p teamPack) rowsEnd() (time.Time, error) {
	var first time.Time
	for i, r := range p.Rows {
		end, err := time.Parse(time.RFC3339, r.InvalidAt)
		if err != nil {
			return first, fmt.Errorf("team pack: row %d: invalid_at is not an RFC 3339 time", i+1)
		}
		if r.ValidFrom != "" {
			from, err := time.Parse(time.RFC3339, r.ValidFrom)
			switch {
			case err != nil:
				return first, fmt.Errorf("team pack: row %d: valid_from is not an RFC 3339 time", i+1)
			case !end.After(from):
				return first, fmt.Errorf("team pack: row %d ends before it begins", i+1)
			case end.Sub(from) > MaxPackTTL:
				return first, fmt.Errorf("team pack: row %d is approved for more than 90 days", i+1)
			}
		}
		if i == 0 || end.Before(first) {
			first = end
		}
	}
	return first, nil
}

// secretRow reports a secret-shaped string in any text of r. A commit id, a
// SHA-256 digest and a generated id have the shape of a key by definition, so
// each passes in its own field and only when it is nothing else. In the text
// and the evidence, prose that may cite a commit, a full commit id passes where
// the words before it name one (CutCommitSHAs).
func secretRow(r Row) bool {
	id, commit, digest := r.ID, r.Source.Row, r.Source.Digest
	if _, ok := GeneratedID(id); ok {
		id = ""
	}
	if len(commit) >= 7 && len(commit) <= 64 && lowerHex(commit) {
		commit = ""
	}
	if len(digest) == 64 && lowerHex(digest) {
		digest = ""
	}
	text := slices.Concat([]string{id, r.Kind, r.Title, r.Clause, CutCommitSHAs(r.Text), r.Source.File, commit, digest, r.Status, r.Tier, r.ValidFrom, r.InvalidAt},
		r.AppliesTo, r.Scope.Paths, r.Scope.Languages, r.Supersedes, r.Contradicts)
	for _, s := range r.Evidence {
		text = append(text, CutCommitSHAs(s))
	}
	for _, s := range r.Steps {
		text = append(text, s.Kind, s.Ref, s.Direction)
	}
	for _, v := range r.Invariants {
		text = append(text, v.Kind, v.Text)
	}
	for _, v := range r.Predicates {
		text = append(text, v.Kind, v.Arg)
	}
	return slices.ContainsFunc(text, secretshape.Secretish)
}

// GeneratedID is the digest digits that end an id a tool made, and whether id
// is one: diagnose- and 12 digits, or altrace-, plain words and 8 digits.
// Either is too few digits to be a key.
func GeneratedID(id string) (digits string, ok bool) {
	if h, ok := strings.CutPrefix(id, "diagnose-"); ok && len(h) == 12 && lowerHex(h) {
		return h, true
	}
	slug, ok := strings.CutPrefix(id, "altrace-")
	i := len(slug) - 9
	if !ok || i < 2 || slug[i] != '-' || !lowerHex(slug[i+1:]) {
		return "", false
	}
	// A key's own prefix is made of plain words too.
	for _, p := range [...]string{"sk-", "rk-", "glpat-", "xox", "key-", "pmak-", "shp", "atatt", "xapp-", "akia", "asia", "abia", "acca", "hvs", "dapi"} {
		if strings.HasPrefix(slug, p) {
			return "", false
		}
	}
	for _, w := range strings.Split(slug[:i], "-") {
		if !plainWord(w) {
			return "", false
		}
	}
	return slug[i+1:], true
}

// plainWord is a word of under 20 lower-case letters, or of at most 10
// lower-case letters and digits that starts with a letter.
func plainWord(w string) bool {
	if w == "" || len(w) >= 20 || w[0] < 'a' || w[0] > 'z' {
		return false
	}
	rest := strings.Trim(w, "abcdefghijklmnopqrstuvwxyz")
	return rest == "" || len(w) <= 10 && strings.Trim(w, "abcdefghijklmnopqrstuvwxyz0123456789") == ""
}

// lowerHex reports lower-case hex digits and nothing else.
func lowerHex(s string) bool { return strings.Trim(s, "0123456789abcdef") == "" }
