// Starter architecture test for Node.
// The test is the source of truth. When archio.arch.md and this file disagree,
// fix archio.arch.md in the same change.
//
// Check the rules in archio.arch.md:
// - a module has the files the map names
// - a module does not import another module's private store
// - an import is allowed only when the allowed-use list names it
// - work starts only at the entrance points named in archio.arch.md

import assert from "node:assert/strict";
import test from "node:test";

test("architecture starter is present", () => {
  assert.equal(typeof test, "function");
});
