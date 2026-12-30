package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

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
languages are not packed. A pack name holds only lower-case letters,
digits, and dashes. include does not write through a symlink or outside
the current directory.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 || args[0] == "" {
			fmt.Fprintln(cmd.ErrOrStderr(), "name a language, for example: archio include node")
			return exitSilent()
		}
		lang := args[0]
		pack := filepath.ToSlash(filepath.Join("packs", lang))
		if info, err := fs.Stat(bundle.FS, pack); !packNameRE.MatchString(lang) || err != nil || !info.IsDir() {
			fmt.Fprintf(cmd.ErrOrStderr(), "no language pack: %s\n", lang)
			return exitSilent()
		}
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		written, err := copyTree(bundle.FS, pack, dir, dir)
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

// packNameRE is the form of a pack folder name. A name such as .. or
// node/test would otherwise name another folder of the bundle.
var packNameRE = regexp.MustCompile(`^[a-z0-9-]+$`)
