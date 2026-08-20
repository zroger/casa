package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:          "casa",
	Short:        "casa CLI",
	SilenceUsage: true,
	Version:      buildVersion(),
	PersistentPreRun: func(_ *cobra.Command, _ []string) {
		setupLogging()
	},
}

// Execute adds all child commands to the root command and sets flags
// appropriately. This is called by main.main(). It only needs to happen
// once to the rootCmd.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().BoolVar(&verbose, "verbose", false, "log at INFO level to stderr")
	rootCmd.PersistentFlags().BoolVar(&debug, "debug", envBool("DEBUG"), "log at DEBUG level to stderr (env: DEBUG)")
}
