# archio.arch.md

This file is the map an agent loads on every turn.
One fact per line. History lives in ADRs. Terms live in archio.glossary.md. How to judge a change lives in archio.audit.md.

## Bird's-eye view

Name the process, the store, and every way work enters. Use the same entrances as Entrance points.

## Runtime shape

Show the path work takes through directories that exist. Quote the call as it is in the code.

## Zones

One row per directory that contains source, at the depth where imports change. A directory with no row means this file is unfinished.

| Zone | Path | May use | Must not use |
| --- | --- | --- | --- |
| name | path/prefix | other paths, or nothing | paths and libraries |

Fill May use and Must not use from the import lines. If the code already crosses a boundary, put that path in May use and add a numbered rule that names the files.

## Invariants

Write every fact a later change could break. There is no maximum. One fact per number. Each rule names a file, a symbol, or a command that exists in this tree.

An import edge belongs in the zone row. Do not repeat it here.

1. Name the file or the symbol, then the fact.

## Where a new thing goes

| You are adding | Where it goes | Also change |
| --- | --- | --- |
| a new part | the path | the zone row, and the rule if one applies |

## Entrance points

The same list as Bird's-eye view. One line each. Name the file that starts that work.
