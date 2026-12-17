package main

import "embed"

// embeddedProfiles enthält die Runtime-Profile für Standalone-Programme.
//
// Die Dateien werden nicht mit dem Quelltext gepflegt, sondern bei der
// Erstellung von VBXC gebaut:
//
//	go run ./cmd/vbxprofiles        (bzw. build/profiles)
//
// Ergebnis sind ein gemeinsames zstd-Archiv (runtime.zst) und ein Manifest
// (manifest.json). Fehlt der Ordnerinhalt in einem Entwicklungsbuild, arbeitet
// VBXC normal; nur der Standalone-Build meldet dann, dass keine Profile
// eingebettet sind.
//
//go:embed all:profiles
var embeddedProfiles embed.FS
