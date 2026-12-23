# Architecture test

This is the shape of an architecture test. Implement it in the language of the project.
The test is the source of truth. When archio.arch.md and the test disagree, the test wins and the file is fixed.

## What to check

- Module structure
- Ownership of data
- The allowed-use list
- Entrance points
- Every numbered rule in archio.arch.md

## How to keep it in sync

1. When you add a rule to archio.arch.md, add a check here.
2. When the test fails, fix the code or update the rule in the same change.
3. Prefer checks of structure over checks of comments.
