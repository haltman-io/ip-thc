// Package version is the single source of truth for the tool's identity.
package version

// Name is the tool's binary name.
const Name = "ip-thc"

// Version is the semantic version. It is a var so release builds can override
// it at link time via -ldflags "-X ...internal/version.Version=vX.Y.Z".
var Version = "v1.1.0"

// UserAgent is the default HTTP User-Agent header value.
var UserAgent = Name + "/" + Version
