// SPDX-License-Identifier: Apache-2.0

package cmd

import (
	"os"

	"github.com/gemaraproj/gemara/internal/cmd/diff"
	"github.com/gemaraproj/gemara/internal/cmd/jsonschema"
	"github.com/gemaraproj/gemara/internal/cmd/projection"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "gemara-tools",
	Short: "Gemara CLI tool for schema conversion and diff",
}

// Execute runs the root command and exits with status 1 on error.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(projection.NewCue2OpenAPICmd())
	rootCmd.AddCommand(jsonschema.NewCue2JSONSchemaCmd())
	rootCmd.AddCommand(diff.NewBreakingCheckCmd())
}
