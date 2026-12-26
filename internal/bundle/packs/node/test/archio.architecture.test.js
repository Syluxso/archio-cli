// Starter architecture test for Node.
// When this test and archio.arch.md disagree, fix archio.arch.md in the same change.
//
// Check the rules in archio.arch.md:
// - every source directory has a Zones row
// - an import is allowed only when that row names it
// - work starts only at the entrance points named in archio.arch.md

import assert from "node:assert/strict";
import test from "node:test";

test("architecture starter is present", () => {
  assert.equal(typeof test, "function");
});
