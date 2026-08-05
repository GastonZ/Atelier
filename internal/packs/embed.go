// Package packs carries the setup manifest and the skill payloads that ship
// inside the binary.
//
// Phase 1 is a hybrid source (design §5.3 addendum): the manifest is fetched
// from the published release when the machine is online — so a wrong package id
// can be corrected without shipping a new binary — while skill payloads always
// come from here. The embedded manifest is the offline fallback and the
// guaranteed-consistent pairing for the embedded skills.
package packs

import (
	"embed"
	"io/fs"
)

//go:embed manifest.yaml
var manifestBytes []byte

//go:embed configs
var payloadFS embed.FS

// Manifest returns the manifest document compiled into this binary.
func Manifest() []byte {
	out := make([]byte, len(manifestBytes))
	copy(out, manifestBytes)
	return out
}

// Payloads returns the embedded config and skill content, rooted so that
// manifest paths like "configs/orquestador.md" resolve directly.
func Payloads() fs.FS { return payloadFS }
