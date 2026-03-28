package web

import "embed"

// StaticFS embeds the static directory contents into the binary.
// Use web.StaticFS to access the embedded files.
//
//go:embed static/*
var StaticFS embed.FS
