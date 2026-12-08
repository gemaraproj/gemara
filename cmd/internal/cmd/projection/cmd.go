// SPDX-License-Identifier: Apache-2.0

package projection

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

type cue2OpenAPIOpts struct {
	schemaDir    string
	outputPath   string
	manifestPath string
	root         string
	version      string
	title        string
}

func NewCue2OpenAPICmd() *cobra.Command {
	opts := cue2OpenAPIOpts{}
	cmd := &cobra.Command{
		Use:   "cue2openapi",
		Short: "Convert CUE schema to OpenAPI YAML",
		Long: `Convert CUE schema definitions to OpenAPI 3.0.3 YAML format.
This command processes CUE files and generates an OpenAPI specification
that can be used for API documentation and validation.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCue2OpenAPI(opts)
		},
	}

	cmd.Flags().StringVarP(&opts.schemaDir, "schema", "s", "../..", "Path to the CUE package directory")
	cmd.Flags().StringVarP(&opts.outputPath, "output", "o", "openapi.yaml", "Output path for OpenAPI schema")
	cmd.Flags().StringVarP(&opts.manifestPath, "manifest", "m", "", "Optional path to write schema→file manifest JSON")
	cmd.Flags().StringVarP(&opts.root, "root", "r", "", "Optional root definition (#Name) whose comment sets spec description")
	cmd.Flags().StringVarP(&opts.version, "version", "v", "", "Optional version string (default: VERSION file in schema dir or \"unknown\")")
	cmd.Flags().StringVarP(&opts.title, "title", "t", "Gemara", "OpenAPI info title")
	return cmd
}

func samePath(p1, p2 string) (bool, error) {
	if p1 == p2 {
		return true, nil
	}

	clean1 := filepath.Clean(p1)
	clean2 := filepath.Clean(p2)
	if clean1 == clean2 {
		return true, nil
	}

	abs1, err1 := filepath.Abs(p1)
	abs2, err2 := filepath.Abs(p2)
	if err1 == nil && err2 == nil && abs1 == abs2 {
		return true, nil
	}

	fi1, statErr1 := os.Stat(p1)
	fi2, statErr2 := os.Stat(p2)
	if statErr1 == nil && statErr2 == nil && os.SameFile(fi1, fi2) {
		return true, nil
	}

	return false, nil
}

// inputFiles lists the files cue2openapi reads from the schema package:
// the CUE sources, the module file and the VERSION file.
func inputFiles(schemaDir string) ([]string, error) {
	sources, err := filepath.Glob(filepath.Join(schemaDir, "*.cue"))
	if err != nil {
		return nil, err
	}
	return append(sources,
		filepath.Join(schemaDir, "cue.mod", "module.cue"),
		filepath.Join(schemaDir, "VERSION"),
	), nil
}

// rejectInputDestinations fails before anything is written if --output or
// --manifest points at one of the files cue2openapi reads.
func rejectInputDestinations(opts cue2OpenAPIOpts) error {
	inputs, err := inputFiles(opts.schemaDir)
	if err != nil {
		return fmt.Errorf("listing input files: %w", err)
	}
	dests := map[string]string{"output": opts.outputPath}
	if opts.manifestPath != "" {
		dests["manifest"] = opts.manifestPath
	}
	for name, dest := range dests {
		for _, in := range inputs {
			same, err := samePath(dest, in)
			if err != nil {
				return fmt.Errorf("comparing %s path and input file: %w", name, err)
			}
			if same {
				return fmt.Errorf("%s path %s is an input file; refusing to overwrite it", name, dest)
			}
		}
	}
	return nil
}

func runCue2OpenAPI(opts cue2OpenAPIOpts) error {
	if opts.manifestPath != "" {
		same, err := samePath(opts.outputPath, opts.manifestPath)
		if err != nil {
			return fmt.Errorf("comparing output and manifest paths: %w", err)
		}
		if same {
			return errors.New("output and manifest paths must not refer to the same file")
		}
	}

	if err := rejectInputDestinations(opts); err != nil {
		return err
	}

	c := NewConverter(opts.manifestPath, opts.root)
	if err := c.Load(opts.schemaDir); err != nil {
		return err
	}
	if err := c.Prep(); err != nil {
		return err
	}
	options := []ConvertOption{WithTitle(opts.title)}
	if opts.version != "" {
		options = append(options, WithVersion(opts.version))
	}
	if err := c.Convert(opts.schemaDir, options...); err != nil {
		return err
	}
	if err := c.Post(); err != nil {
		return err
	}
	if err := c.WriteOpenAPI(opts.outputPath); err != nil {
		return err
	}
	if opts.manifestPath != "" {
		if err := c.WriteManifest(opts.manifestPath); err != nil {
			return err
		}
	}

	fmt.Printf("OpenAPI schema generated successfully at %s\n", opts.outputPath)
	return nil
}
