// Package cmd implements the casa CLI's commands.
package cmd

import (
	"log/slog"
	"os"
	"strconv"
	"time"

	charmlog "charm.land/log/v2"
)

var (
	verbose bool
	debug   bool
)

func envBool(key string) bool {
	v, err := strconv.ParseBool(os.Getenv(key))
	return err == nil && v
}

func setupLogging() {
	opts := charmlog.Options{Level: charmlog.WarnLevel}
	switch {
	case debug:
		opts.Level = charmlog.DebugLevel
		opts.ReportTimestamp = true
		opts.TimeFormat = time.RFC3339
	case verbose:
		opts.Level = charmlog.InfoLevel
	}
	slog.SetDefault(slog.New(charmlog.NewWithOptions(os.Stderr, opts)))
}
