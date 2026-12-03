package buildinfo

// Version is the user-visible application version. Release builds override it
// with -ldflags "-X s3s/internal/buildinfo.Version=<version>".
var Version = "0.1.0-dev"
