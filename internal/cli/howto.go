package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

const howtoArch = `archio.arch.md is the file an agent loads on every turn.

It stays short. It states only what a test or a review can check.
When it and the architecture test disagree, the test is right and this file is fixed in the same change.

Required sections:
- Bird's-eye view
- Runtime shape
- Module map
- Invariants
- Allowed dependencies
- Where a new thing goes
- Entrance points

Terms live in archio.glossary.md.
How a pull request is judged lives in archio.audit.md.
History lives in ADRs, not in this file.
`

const howtoAudit = `archio.audit.md is how a pull request is judged against archio.arch.md.

The auditor sees the diff, archio.arch.md, and archio.glossary.md.
The auditor does not merge.

Report only these three lists:
- Compliance. The diff makes a rule in archio.arch.md false, or breaks a rule the tests enforce.
- Slop. A tidy in this pull request that does not change what the product does.
- Questions. A product question nobody has answered. Ask it. Do not guess.

Required sections: Compliance, Slop, Questions, Report.
`

var howtoText = map[string]string{
	"arch":  howtoArch,
	"audit": howtoAudit,
}

var howtoCmd = &cobra.Command{
	Use:   "howto <topic>",
	Short: "Print the rules for arch or audit",
	Long: `Print the rules for one topic.

Topics are arch and audit.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			fmt.Fprintln(cmd.ErrOrStderr(), "topics: arch, audit")
			return exitSilent()
		}
		text, ok := howtoText[args[0]]
		if !ok {
			fmt.Fprintln(cmd.ErrOrStderr(), "topics: arch, audit")
			return exitSilent()
		}
		fmt.Fprintln(cmd.OutOrStdout(), strings.TrimRight(text, "\n"))
		return nil
	},
}
