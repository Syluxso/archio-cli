# archio.glossary.md

The only terms this command uses. Use these words.

## Command

One action the binary runs: `init`, `health`, `include`, `howto`, or `draft`.

## Project file

`.archio/project.yaml`. It names the protocol files and the exceptions.

## Protocol file

One of `archio.arch.md`, `archio.audit.md`, `archio.glossary.md`, or `archio.tests.example.md` in the project root. `init` does not write these.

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
