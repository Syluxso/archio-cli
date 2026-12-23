# archio.audit.md

How a pull request is judged against archio.arch.md.
The auditor sees the diff, archio.arch.md, and archio.glossary.md. The auditor does not merge.

## Compliance

- Does the change make a numbered rule in archio.arch.md false?
- Are new dependencies listed in the allowed-use table?
- Does a new file stay inside the module that owns that work?

## Slop

- Does this change add a file, an abstraction, or a parameter it does not need?
- Does a comment restate what the code already says?

## Questions

- Is a new term missing from archio.glossary.md?
- Is a new entrance or job unnamed in archio.arch.md?
- Does the architecture test cover the new rule?

## Report

Pass, or list each violation with the rule number. Then list slop. Then list open questions.
