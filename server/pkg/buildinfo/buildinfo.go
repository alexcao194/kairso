// Package buildinfo holds facts stamped into the binary at build time.
package buildinfo

// Version is the release tag (e.g. v0.7.0), set with
// -ldflags "-X github.com/alexcao194/kairso/pkg/buildinfo.Version=<tag>"; "dev" for local builds.
var Version = "dev"
