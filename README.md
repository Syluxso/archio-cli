# archio-cli

Command line for the archio protocol.

Binary name is `archio`. Module `github.com/Syluxso/archio-cli`.

The protocol files in a project are `archio.arch.md`, `archio.audit.md`, `archio.glossary.md`, `archio.tests.example.md`, and `archio.pr.md`.

The main package is `cmd/archio`, so `go install` names the binary `archio`:

```bash
go install github.com/Syluxso/archio-cli/cmd/archio@latest
```

From a checkout of this repository:

```bash
go install ./cmd/archio
```

Go 1.26 or newer is required. Run the checks with `go test ./...`.

## Commands

```text
$ archio
Command line for the archio protocol

Usage:
  archio [command]

Available Commands:
  audit       Print compliance, slop, and questions for the current change
  compose     Ask for pr or ticket rules and render the protocol files
  draft       Print the brief that fills the archio files from this codebase
  health      Check the protocol files named in .archio/project.yaml
  help        Help about any command
  howto       Print the rules for arch, audit, or pr
  include     Copy a language starter into this directory
  init        Create .archio and copy the protocol examples

Flags:
  -h, --help      help for archio
  -v, --version   version for archio

Use "archio [command] --help" for more information about a command.
```

```text
$ archio --version
archio version 0.1.0
```

An unknown command exits 1:

```text
$ archio nope
error: unknown command "nope" for "archio"
```

`archio <command> --help` prints the longer text for that command.

## draft

`archio draft` prints a brief for an agent that writes the protocol files from this codebase. It does not write those files and it does not call a model.

Before `init`:

```text
$ archio draft
missing .archio/project.yaml
run archio init
```

After `init`, when the tree has no source file:

```text
$ archio draft
no codebase to read
```

When source files exist, the brief names the paths in `.archio/project.yaml`. A Node file adds `archio include node`. A protocol file that is already present is named, and the brief says to change only what the code contradicts. The brief ends with `archio health`.

In this repository the files already exist and a Node file is present:

```text
$ archio draft
Build the archio files from this codebase.

Read the tree. Skip .git, .archio, vendor, and node_modules.
Read .archio/examples for the section shape only. Names in those examples are not this repository.

Write these files:
- archio.arch.md
- archio.audit.md
- archio.glossary.md
- archio.tests.example.md
- archio.pr.md

Take module names, entrances, and rules from this code. A rule in archio.arch.md has to be something archio health or a test can check.
archio.glossary.md lists only terms this code uses. archio.audit.md stays the review procedure.

These files already exist: archio.arch.md, archio.audit.md, archio.glossary.md, archio.tests.example.md, archio.pr.md. Read them and change only what the code contradicts.

Run archio include node.

Run archio health. Edit the files until it prints ok.
```

## init

`archio init` creates `.archio/` in the current directory. It writes `.archio/project.yaml` when that file is absent. It copies the protocol examples into `.archio/examples`. It writes `archio.pr.md` when that file is absent, and it does not replace it. It does not write the other protocol files into the project root.

```text
$ archio init
wrote .archio/project.yaml
wrote .archio/examples
wrote archio.pr.md
```

A second run keeps the existing yaml and copies the examples again:

```text
$ archio init
.archio/project.yaml already exists
wrote .archio/examples
```

`.archio/project.yaml`:

```yaml
version: 1
examples: .archio/examples
files:
  arch: archio.arch.md
  audit: archio.audit.md
  glossary: archio.glossary.md
  tests: archio.tests.example.md
  pr: archio.pr.md
exceptions:
  []
```

The examples directory then holds:

```text
.archio/examples/archio.arch.example.md
.archio/examples/archio.audit.example.md
.archio/examples/archio.glossary.example.md
.archio/examples/archio.tests.example.md
.archio/examples/archio.pr.example.md
```

A second `init` does not print `wrote archio.pr.md` when that file is already present. `include` writes `archio.pr.md` the same way: only when the file is absent.

## health

`archio health` reads `.archio/project.yaml`. It checks each listed file. For `arch`, `audit`, `pr`, and a markdown `tests` file, it also checks the required headings. Exit 0 means no findings. Exit 1 means a finding, or no project file.

Before `init`:

```text
$ archio health
missing .archio/project.yaml
run archio init
```

After `init`, `archio.pr.md` is present. The other protocol files are still missing:

```text
$ archio health
missing file arch: archio.arch.md
missing file audit: archio.audit.md
missing file glossary: archio.glossary.md
missing file tests: archio.tests.example.md
file pr: archio.pr.md ok
section pr: Branch ok
section pr: What ok
section pr: Diagram ok
section pr: NOTES ok
```

When every file and section is present, each check is one line and the last line is `ok`:

```text
$ archio health
file arch: archio.arch.md ok
section arch: Bird's-eye view ok
section arch: Runtime shape ok
section arch: Module map ok
section arch: Invariants ok
section arch: Allowed dependencies ok
section arch: Where a new thing goes ok
section arch: Entrance points ok
file audit: archio.audit.md ok
section audit: Compliance ok
section audit: Slop ok
section audit: Questions ok
section audit: Report ok
file glossary: archio.glossary.md ok
file tests: archio.tests.example.md ok
section tests: What to check ok
section tests: How to keep it in sync ok
file pr: archio.pr.md ok
section pr: Branch ok
section pr: What ok
section pr: Diagram ok
section pr: NOTES ok
ok
```

A missing heading is a `missing` line. The passing checks stay in the list, and there is no final `ok`:

```text
$ archio health
file arch: archio.arch.md ok
section arch: Bird's-eye view ok
missing section arch: Runtime shape
section arch: Module map ok
```

The other checks follow. An exception prints `skipped file` or `skipped section` instead of `ok`.

Required sections:

| File | Sections |
| --- | --- |
| `archio.arch.md` | Bird's-eye view, Runtime shape, Module map, Invariants, Allowed dependencies, Where a new thing goes, Entrance points |
| `archio.audit.md` | Compliance, Slop, Questions, Report |
| `archio.tests.example.md` | What to check, How to keep it in sync |
| `archio.pr.md` | Branch, What, Diagram, NOTES |

`archio.glossary.md` has no required sections. A `tests` path that does not end in `.md` is checked only as a file.

When `.archio/pr.yaml` exists, the `pr` headings come from that file. When `.archio/ticket.yaml` exists, the `ticket` headings come from that file. The table above is the list when those yaml files are absent.

Add an exception to silence one finding. The value is a file key, or `key:Section`:

```yaml
exceptions:
  - tests
  - "arch:Runtime shape"
```

`tests` hides every finding for that file. `"arch:Runtime shape"` hides that one section.

## include

`archio include <lang>` copies a language starter into the current directory. It does not replace a file that is already there.

```text
$ archio include node
wrote test/archio.architecture.test.js
```

When `archio.pr.md` is absent, the same command also prints `wrote archio.pr.md`. It does not replace that file.

A second run prints:

```text
$ archio include node
node pack already present
```

Errors exit 1:

```text
$ archio include
name a language, for example: archio include node

$ archio include python
no language pack: python
```

## howto

`archio howto <topic>` prints the rules for one topic. Topics are `arch`, `audit`, and `pr`.

```text
$ archio howto arch
archio.arch.md is the file an agent loads on every turn.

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
```

```text
$ archio howto audit
archio.audit.md is how a pull request is judged against archio.arch.md.

The auditor sees the diff, archio.arch.md, and archio.glossary.md.
The auditor does not merge.

Report only these three lists:
- Compliance. The diff makes a rule in archio.arch.md false, or breaks a rule the tests enforce.
- Slop. A tidy in this pull request that does not change what the product does.
- Questions. A product question nobody has answered. Ask it. Do not guess.

Required sections: Compliance, Slop, Questions, Report.
```

A missing or unknown topic exits 1:

```text
$ archio howto
topics: arch, audit, pr
```

```text
$ archio howto pr
archio.pr.md is the branch name and the pull request body.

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
```

## compose

`archio compose pr` writes `.archio/pr.yaml`. `archio compose ticket` writes `.archio/ticket.yaml`. The yaml is the source of truth. A typed answer replaces the default. Press enter to keep the default.

Flags skip the questions:

```text
$ archio compose pr --from dev --into main --pattern '{type}/{ticket-id}-{slug}' --type ship --section Summary --constraint 'no force push'
wrote .archio/pr.yaml

$ archio compose ticket --movement 'Backlog -> Build' --constraint 'a card moves only along these rows'
wrote .archio/ticket.yaml
```

With no flags, `compose pr` asks six questions. Each question shows a default in brackets. Press enter to keep it, or type a replacement.

```text
$ archio compose pr
Branch from [main]:
Merge into [main]:
Branch pattern [{type}/{ticket-id}-{slug}]:
Types, comma-separated [feat, fix, chore]:
Sections, comma-separated [What, Diagram, NOTES]:
Constraints, comma-separated [none]:
wrote .archio/pr.yaml
```

`compose ticket` asks for one movement rule per line. Press enter on the first line to keep `Backlog -> Build` and `Build -> Done`. A typed line replaces those defaults. An empty line ends the list. Constraints default to none.

Flags do not fill a value you omit. `--from`, `--into`, and `--pattern` are required together. A flag run that omits them exits 1:

```text
$ archio compose pr --type ship
from, into, and pattern are required
```

`archio compose render` writes `archio.pr.md` and `archio.ticket.md` from the yaml files that exist. `archio compose render pr` or `archio compose render ticket` writes one of them. When `.archio/project.yaml` exists, render adds the matching path. `archio health` then checks the sections named in the yaml.

When neither yaml file exists:

```text
$ archio compose render
missing .archio/pr.yaml
missing .archio/ticket.yaml
```

## audit

`archio audit` reads the protocol files and the current change. It prints three lists. It does not edit files and it does not read tickets.

Compliance names a numbered rule the change makes false, or an allowed-use row it breaks. Slop names a new file the protocol does not ask for, when `archio.audit.md` asks about files. Questions names a new heading that `archio.glossary.md` does not define, when the audit file asks that question.

In a git repository the change is `git status`. Outside git, the command reads the tree and checks numbered rules only.

Before `init`:

```text
$ archio audit
missing .archio/project.yaml
run archio init
```

A clean change prints the three headings and ends with `ok`. Exit 0:

```text
$ archio audit
## Compliance
## Slop
## Questions
ok
```

A finding exits 1. The last line is not `ok`. The finding names the numbered rule, the file, or the heading.
