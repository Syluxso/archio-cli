# archio.glossary.md

The only terms this command uses. Use these words.

## Command

One action the binary runs: `init`, `health`, `include`, `howto`, `draft`, `compose`, or `audit`.

## Project file

`.archio/project.yaml`. It names the protocol files, the exceptions, the heading aliases, and the checks.

## Protocol file

One of `archio.arch.md`, `archio.audit.md`, `archio.glossary.md`, `archio.tests.example.md`, or `archio.pr.md`. `init` writes the mapped pr file when it is absent. `init` does not write the other four.

## Example

A shape file under `.archio/examples`. Names in an example are not this repository.

## Pack

A language starter embedded under `internal/bundle/packs`. `include` copies it and does not replace a file that is already there.

## Brief

The text `draft` prints. The agent writes the protocol files. The command does not.

## Finding

One missing file or missing section that `health` prints. An exception in the project file silences a finding.

## Silent error

An exit that already printed its own lines. `Execute` does not prefix it with `error:`.

## Ticket-id

The ticket key in a branch name. In `{type}/{ticket-id}-{slug}` it is the middle part, such as `ARCH-5`.

## Slug

The short name in a branch name. It is lowercase words separated by hyphens. In `{type}/{ticket-id}-{slug}` it is the last part.

## Heading alias

A `headings:` line in the project file. It maps a required heading to the heading the repository already uses. The form is `key:Required heading=Repo heading`.

## Module root

The directory under which a short module name in the allowed-use table lives. `module_root: src/services` makes a row named `billing` mean `src/services/billing`.

## Must not use

An optional third column of the allowed-use table. The row refuses those import paths, including the standard library. The longest matching row wins. An empty cell refuses nothing.
