package version

// Version is injected at Docker/release build time via:
//
//	go build -ldflags="-s -w -X app/version.Version=v1.1.0"
//
// In local development (go run / air) it defaults to "dev".
var Version = "dev"
