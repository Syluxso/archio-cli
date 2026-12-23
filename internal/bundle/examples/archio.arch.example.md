# archio.arch.md

This file is the stable, enforceable map of the system.
It is kept short. Detailed history lives in ADRs. Terms live in archio.glossary.md. How to judge a change lives in archio.audit.md.

When this file and the architecture test disagree, the test is right and this file is fixed.

## Bird's-eye view

Say what the system is, in a few lines. Name the process, the store, and where work enters.

## Runtime shape

Show the path work takes, from an entrance to a service method.

## Module map

Name each module and the one job it owns.

## Invariants

Number only the rules a test or a review can check.

## Allowed dependencies

A table of which module may use which.

## Where a new thing goes

A table: what you are adding, where it goes, and what else must change.

## Entrance points

The only places work may start.
