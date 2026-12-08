import { test } from "node:test";
import * as assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { openAwards } from "./imports/features/user/user.js";
import { badgeFor, visible } from "./imports/features/lookups/lookups.js";

import * as base from "./imports/features/shared/base.js";
import { badges, RoleMembers } from "./imports/features/shared/base.js";

const bytes = (name) => new Uint8Array(readFileSync(new URL("./imports/bin/" + name, import.meta.url)));
// flip is the file with its last byte changed: a chunk or head checksum no longer holds (BINARY.md §6.1).
const flip = (b) => {
  const c = b.slice();
  c[c.length - 1] ^= 1;
  return c;
};

test("an imported enum, table id and types-mode record are read across modules (CODEGEN.md §2.8, §5.8)", () => {
  const awards = openAwards(bytes("awards.cbin"));
  const a = awards.find("a");
  assert.equal(a.badge, "gold");
  assert.equal(a.tone, "red");
  assert.equal(a.weights.get("red"), 1);
  assert.deepEqual({ ...a.pin }, { place: "here", count: 1, weight: 2.5 });
  assert.ok(Object.isFrozen(a.pin));
});

test("another module's file is refused at its checksum, naming the file (BINARY.md §6.1)", () => {
  assert.throws(() => openAwards(flip(bytes("awards.cbin"))).all, /^Error: awards\.cbin: byte \d+: the checksum of chunk \d+ does not match; rebuild or re-fetch the file$/);
});

test("a lookup over an imported enum indexes through a private index of its Members (CODEGEN.md §5.10)", () => {
  assert.equal(RoleMembers.indexOf("admin"), 1);
  assert.equal("RoleIndex" in base, false);
  assert.equal(visible("member"), false);
  assert.equal(visible("admin"), true);
  assert.equal(badgeFor("member"), "iron");
  assert.equal(badgeFor("admin"), "gold");
  assert.equal(badges.find(badgeFor("admin")).label, "Gold");
});
