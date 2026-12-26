package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

const howtoArch = `archio.arch.md is the file an agent loads on every turn.

One fact per line. Write as many numbered rules as there are facts. There is no maximum.
Each rule names a file, a symbol, or a command in the tree.
List every source directory in Zones before writing a sentence. One row per directory. Fill May use from the import lines.
Bird's-eye view and Entrance points name the same entrances.
Do not copy an example sentence into the file.
archio health checks the headings. You check that every directory has a row.

Required sections:
- Bird's-eye view
- Runtime shape
- Zones
- Invariants
- Where a new thing goes
- Entrance points

Terms live in archio.glossary.md. A glossary line is the word in the code, then the class or table name.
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

const howtoPR = `archio.pr.md is the branch name and the pull request body.

## Branch

{type}/{ticket-id}-{slug}

type is feat, fix, or chore. ticket-id is the ticket key. slug is lowercase words separated by hyphens.

## What

Bullets. One bullet for each change a reviewer can check.

## Diagram

Optional. A mermaid diagram when the change moves data or control between parts. Write None when there is no diagram.

## NOTES

Optional. Limits, follow-ups, and anything the diff does not show. Write None when there are no notes.

Required sections: Branch, What, Diagram, NOTES.
`

const howtoTopicsLine = "topics: arch, audit, pr"

var howtoText = map[string]string{
	"arch":  howtoArch,
	"audit": howtoAudit,
	"pr":    howtoPR,
}

var howtoCmd = &cobra.Command{
	Use:   "howto <topic>",
	Short: "Print the rules for arch, audit, or pr",
	Long: `Print the rules for one topic.

Topics are arch, audit, and pr.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			fmt.Fprintln(cmd.ErrOrStderr(), howtoTopicsLine)
			return exitSilent()
		}
		text, ok := howtoText[args[0]]
		if !ok {
			fmt.Fprintln(cmd.ErrOrStderr(), howtoTopicsLine)
			return exitSilent()
		}
		fmt.Fprintln(cmd.OutOrStdout(), strings.TrimRight(text, "\n"))
		return nil
	},
}
