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

Run archio include node.

Run archio health. Edit the files until it prints ok.
```

## init

`archio init` creates `.archio/` in the current directory. It writes `.archio/project.yaml` when that file is absent. It copies the protocol examples into `.archio/examples`. It does not write the protocol files into the project root.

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

`init` also writes `archio.pr.md` in the project root when that file is absent. It does not replace it. `include` does the same.

## health

`archio health` reads `.archio/project.yaml`. It checks each listed file. For `arch`, `audit`, and a markdown `tests` file, it also checks the required headings. Exit 0 means no findings. Exit 1 means a finding, or no project file.

Before `init`:

```text
$ archio health
missing .archio/project.yaml
run archio init
```

After `init`, before the project files exist:

```text
$ archio health
missing file arch: archio.arch.md
missing file audit: archio.audit.md
missing file glossary: archio.glossary.md
missing file tests: archio.tests.example.md
missing file pr: archio.pr.md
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
wrote archio.pr.md
```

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

`archio howto pr` prints the branch pattern `{type}/{ticket-id}-{slug}` and the sections Branch, What, Diagram, and NOTES.

## compose

`archio compose pr` writes `.archio/pr.yaml`. `archio compose ticket` writes `.archio/ticket.yaml`. The yaml is the source of truth. Types, sections, and movement rules are whatever you supply.

Flags skip the questions:

```text
$ archio compose pr --from dev --into main --pattern '{type}/{ticket-id}-{slug}' --type ship --section Summary --constraint 'no force push'
wrote .archio/pr.yaml

$ archio compose ticket --movement 'Backlog -> Build' --constraint 'a card moves only along these rows'
wrote .archio/ticket.yaml
```

With no flags, `compose pr` asks: branch from, merge into, branch pattern, types, sections, and constraints. Each question shows a default in brackets. Press enter to keep it, or type a replacement. The defaults are `main`, `main`, `{type}/{ticket-id}-{slug}`, `feat, fix, chore`, and `What, Diagram, NOTES`. Constraints default to none. `compose ticket` asks for one movement rule per line. Press enter on the first line to keep `Backlog -> Build` and `Build -> Done`. A typed line replaces those defaults. Constraints default to none.

`archio compose render` writes `archio.pr.md` and `archio.ticket.md` from the yaml files that exist. `archio compose render pr` or `archio compose render ticket` writes one of them. When `.archio/project.yaml` exists, render adds the matching path. `archio health` then checks the sections named in the yaml.

## audit

`archio audit` reads the protocol files and the current change. It prints Compliance, Slop, and Questions. A clean change ends with `ok` and exits 0. A finding exits 1 and names the numbered rule. The command does not edit files and does not read tickets.

In a git repository the change is `git status`. Outside git, the command reads the tree. It checks a numbered rule only when that rule's own words say what to measure, such as the only `main` package or the only direct module in `go.mod`.
