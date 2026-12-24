# archio.glossary.md

The only terms this command uses. Use these words.

## Command

One action the binary runs: `init`, `health`, `include`, `howto`, `draft`, `compose`, or `audit`.

## Project file

`.archio/project.yaml`. It names the protocol files and the exceptions.

## Protocol file

One of `archio.arch.md`, `archio.audit.md`, `archio.glossary.md`, `archio.tests.example.md`, or `archio.pr.md`. `init` writes `archio.pr.md` when it is absent. `init` does not write the other four.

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
