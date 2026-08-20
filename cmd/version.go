package cmd

import rdebug "runtime/debug"

// version is set at build time via -ldflags.
var version = ""

func buildVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := rdebug.ReadBuildInfo(); ok && bi.Main.Version != "" {
		return bi.Main.Version
	}
	return "dev"
}
