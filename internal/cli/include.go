package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/Syluxso/archio-cli/internal/bundle"
)

var includeCmd = &cobra.Command{
	Use:   "include <lang>",
	Short: "Copy a language starter into this directory",
	Long: `Copy the named language pack into the current directory.

include does not replace a file that is already there. The node pack
writes test/archio.architecture.test.js. It also writes the mapped pr
file when that file is absent. The default path is archio.pr.md. Other
languages are not packed.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 || args[0] == "" {
			fmt.Fprintln(cmd.ErrOrStderr(), "name a language, for example: archio include node")
			return exitSilent()
		}
		lang := args[0]
		pack := filepath.ToSlash(filepath.Join("packs", lang))
		if _, err := fs.Stat(bundle.FS, pack); err != nil {
			fmt.Fprintf(cmd.ErrOrStderr(), "no language pack: %s\n", lang)
			return exitSilent()
		}
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		written, err := copyTree(bundle.FS, pack, dir)
		if err != nil {
			return err
		}
		if len(written) == 0 {
			fmt.Fprintf(cmd.OutOrStdout(), "%s pack already present\n", lang)
		} else {
			for _, file := range written {
				fmt.Fprintf(cmd.OutOrStdout(), "wrote %s\n", file)
			}
		}
		return seedPullRequest(cmd, dir)
	},
}
