# archio.arch.md

This file is the stable, enforceable map of the archio command.
It is kept short. Detailed history lives in ADRs. Terms live in archio.glossary.md. How to judge a change lives in archio.audit.md.

When this file and the architecture test disagree, the test is right and this file is fixed.

## Bird's-eye view

`archio` is one Go binary. It has no database and no network call. Work enters as one command in the current directory. The binary reads and writes files there. The main package is `cmd/archio`, so `go install` names the binary `archio`.

## Runtime shape

```text
archio <command>
  cmd/archio → cli.Execute → one cobra command
    init    → write .archio/project.yaml if absent, copy embedded examples, write the mapped pr file if absent
    health  → read project.yaml, check files and headings
    include → copy packs/<lang> into the current directory
    howto   → print the text for arch or audit
    draft   → scan the tree and print a brief
    compose → write .archio/pr.yaml or .archio/ticket.yaml, then render the markdown
    audit   → read the protocol files and the current change, then print three lists
```

A command that already printed its result returns a silent error. `Execute` does not add `error:` to that result. Any other error is printed on stderr as `error:` and the process exits 1.

## Module map

```text
cmd/archio          the process. Calls cli.Execute and exits 1 on error.
internal/cli        the commands, the copy helper, and the brief.
internal/project    reads and writes .archio/project.yaml.
internal/bundle     the embedded examples and language packs.
```

## Invariants

1. The only `main` package is `cmd/archio`.
2. `root` registers `init`, `health`, `include`, `howto`, `draft`, `compose`, and `audit`, and no other command.
3. `init` does not write `archio.arch.md`, `archio.audit.md`, `archio.glossary.md`, or `archio.tests.example.md` into the project root.
4. `health` exits 1 when `.archio/project.yaml` is missing or lists no files, or when a listed file or required section is missing. It prints `ok` when every check passes.
5. `include` does not replace a file that is already present.
6. The only language pack is `node`, at `internal/bundle/packs/node`.
7. `howto` accepts only `arch`, `audit`, and `pr`.
8. `draft` prints a brief and does not write the protocol files.
9. The `go.mod` require block lists only `github.com/spf13/cobra`.
10. `init` and `include` write the mapped pr file when it is absent, and they do not replace it.

## Allowed dependencies

| Module | May use |
| --- | --- |
| cmd/archio | internal/cli |
| internal/cli | internal/bundle, internal/project, github.com/spf13/cobra |
| internal/project | nothing in this module |
| internal/bundle | nothing in this module |

The standard library is allowed in every module.

## Where a new thing goes

| You are adding | Where it goes | Also change |
| --- | --- | --- |
| A command | `internal/cli/<name>.go` | `root.AddCommand` in `internal/cli/root.go`, and a rule in this file |
| A language pack | `internal/bundle/packs/<lang>/` | Invariant 6 |
| A required heading | `sections` in `internal/cli/health.go` | The matching section list in this file |
| A heading alias | `headings:` in `.archio/project.yaml` | Nothing in `sections` |
| A protocol example | `internal/bundle/examples/` | Nothing else, until a project runs `init` again |

## Entrance points

Work starts only as one of these commands: `init`, `health`, `include`, `howto`, `draft`, `compose`, `audit`. `archio` with no command, `-h`, and `-v` print help or the version and do not change files. The embedded examples and packs do nothing until `init` or `include` copies them.
