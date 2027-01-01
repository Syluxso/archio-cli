# Architecture test

This is the shape of an architecture test for the archio command.
The test is the source of truth. When archio.arch.md and the test disagree, the test wins and the file is fixed.

## What to check

- The only `main` package is `cmd/archio`.
- `root` registers `init`, `health`, `include`, `howto`, `draft`, `compose`, and `audit`, and no other command.
- `init` does not write the four protocol files into the project root.
- `health` exits 1 for a missing project file, a project file that lists no files, a missing protocol file, or a missing required section, and prints `ok` when they pass.
- `include` does not replace an existing file, and the only pack is `node`.
- `howto` accepts only `arch`, `audit`, and `pr`.
- `draft` does not write the protocol files.
- `init` and `include` write the mapped pr file when it is absent, and they do not replace it.
- `go.mod` requires only `github.com/spf13/cobra`.
- Every numbered rule in archio.arch.md.

## How to keep it in sync

1. When you add a rule to archio.arch.md, add a check here.
2. When the test fails, fix the code or update the rule in the same change.
3. Prefer checks of structure over checks of comments.
