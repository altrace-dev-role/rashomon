// Package gad keeps the three records of a review apart. They are never merged:
// one does not prove another.
package gad

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

// Kind says which of the three records a value belongs to.
type Kind string

const (
	// KindG is project intelligence: what the project knows.
	KindG Kind = "G"
	// KindA is the agent's side: what it was exposed to, or demonstrably
	// acted upon.
	KindA Kind = "A"
	// KindD is what was independently observed.
	KindD Kind = "D"
)

// Exposure is one thing an agent was given, with what is needed to check the
// claim: the digest of the exact bytes, the route they took and their order.
type Exposure struct {
	GAD     Kind   `json:"gad"`
	Digest  string `json:"digest"`
	Channel string `json:"channel"`
	Seq     int    `json:"seq"`
	Text    string `json:"text"`
}

// ErrExposure is a record that cannot be checked, or that does not check out.
var ErrExposure = errors.New("gad: exposure refused")

// Sealed is e with its kind and digest. A digest it arrives with has to be the
// digest of its text.
func (e Exposure) Sealed() (Exposure, error) {
	sum := sha256.Sum256([]byte(e.Text))
	digest := "sha256:" + hex.EncodeToString(sum[:])
	switch {
	case e.Channel == "" || e.Seq <= 0 || e.Text == "":
		return Exposure{}, fmt.Errorf("%w: it needs a channel, a place in the order and its text", ErrExposure)
	case e.GAD != "" && e.GAD != KindA:
		return Exposure{}, fmt.Errorf("%w: kind %q is not what an agent was given", ErrExposure, e.GAD)
	case e.Digest != "" && e.Digest != digest:
		return Exposure{}, fmt.Errorf("%w: the digest is not the digest of the text", ErrExposure)
	}
	e.GAD, e.Digest = KindA, digest
	return e, nil
}
