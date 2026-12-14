import { test } from "node:test";
import * as assert from "node:assert/strict";
import { decodePin, parsePin } from "./codedref_types/features/a/a.js";

const pin = (extra) => ({ tier: "gold", kind: "ranked", pick: "tin", ipick: "sword", bonus: 3, rank: "low", ...extra });
const refused = (extra, path, text) => assert.throws(() => decodePin(pin(extra)), new Error("Pin: $." + path + ": " + text));

test("a ref into another package's coded table reads as its coded id in every position (CODEGEN.md §5.8, §5.6)", () => {
  const p = decodePin(pin({ maybe: "tin", more: ["tin"], gaps: [null, "gold"], grid: [["gold"], ["tin"]], byTier: { tin: 1 }, toTier: { x: "gold" }, either: "none" }));
  assert.deepEqual([p.tier, p.maybe, ...p.more, ...p.gaps, ...p.grid.flat(), ...p.byTier.keys(), ...p.toTier.values()], ["gold", "tin", "tin", null, "gold", "gold", "tin", "tin", "gold"]);
  assert.deepEqual({ ...p.pick }, { branch: "ranked", value: "tin" });
  assert.deepEqual({ ...p.bonus }, { branch: "warm", value: 3 });
  assert.deepEqual({ ...decodePin(pin({ tier: "tin", bonus: "x" })).bonus }, { branch: "cold", value: "x" });
  assert.equal(parsePin('{"tier": "tin", "kind": "plain", "pick": 2, "ipick": 4, "bonus": "y", "rank": "high"}').rank, "high");
  const q = decodePin(pin({ item: "sword", items: ["shield"], byItem: { sword: 2 }, grant: { tier: "tin", item: "shield", items: ["sword"], byItem: { shield: 1 } } }));
  assert.deepEqual([q.item, ...q.items, ...q.byItem.keys(), q.grant.item, ...q.grant.items, ...q.grant.byItem.keys()], ["sword", "shield", "sword", "shield", "sword", "shield"]);
  const r = decodePin(pin({ igaps: [null, "shield"], igrid: [["sword"], ["shield"]], toItem: { x: "sword" }, ieither: "none", gem: "ruby", toGem: { y: "opal" }, box: { gem: "opal", gems: ["ruby"] } }));
  assert.deepEqual([...r.igaps, ...r.igrid.flat(), ...r.toItem.values(), r.ieither, r.gem, ...r.toGem.values(), r.box.gem, ...r.box.gems], [null, "shield", "sword", "shield", "sword", "none", "ruby", "opal", "opal", "ruby"]);
  assert.deepEqual({ ...r.ipick }, { branch: "ranked", value: "sword" });
});

test("a ref into another package's baked table that is not coded is `unknown value <key>` in this package's class, `no entry <key>` in this file's reader of the owner's class (CODEGEN.md §5.8, §2.8)", () => {
  refused({ item: "axe" }, "item", "unknown value axe");
  refused({ items: ["sword", "axe"] }, "items[1]", "unknown value axe");
  refused({ byItem: { axe: 1 } }, "byItem.axe", "unknown value axe");
  refused({ igaps: [null, "axe"] }, "igaps[1]", "unknown value axe");
  refused({ igrid: [["sword"], ["shield", "axe"]] }, "igrid[1][1]", "unknown value axe");
  refused({ toItem: { x: "axe" } }, "toItem.x", "unknown value axe");
  refused({ ipick: "axe" }, "ipick", "unknown value axe");
  assert.equal(decodePin(pin({ ieither: "axe" })).ieither, "axe");
  const grant = (extra) => ({ grant: { tier: "gold", ...extra } });
  refused(grant({ item: "axe" }), "grant.item", "no entry axe");
  refused(grant({ items: ["axe"] }), "grant.items[0]", "no entry axe");
  refused(grant({ byItem: { axe: 1 } }), "grant.byItem.axe", "no entry axe");
});

test("a ref into another package's embedded table reads as a baked one's: `unknown value <key>` in this package's class, `no entry <key>` in this file's reader of the owner's class (CODEGEN.md §5.8, §2.8)", () => {
  refused({ gem: "jade" }, "gem", "unknown value jade");
  refused({ toGem: { y: "jade" } }, "toGem.y", "unknown value jade");
  refused({ box: { gem: "jade" } }, "box.gem", "no entry jade");
  refused({ box: { gem: "ruby", gems: ["opal", "jade"] } }, "box.gems[1]", "no entry jade");
});

test("in this package's class a key the coded id lacks is `unknown value <key>`, whatever the owner's mode (CODEGEN.md §5.8, §5.13)", () => {
  refused({ tier: "lead" }, "tier", "unknown value lead");
  refused({ maybe: "lead" }, "maybe", "unknown value lead");
  refused({ more: ["tin", "lead"] }, "more[1]", "unknown value lead");
  refused({ gaps: [null, "lead"] }, "gaps[1]", "unknown value lead");
  refused({ grid: [["tin"], ["gold", "lead"]] }, "grid[1][1]", "unknown value lead");
  refused({ byTier: { lead: 1 } }, "byTier.lead", "unknown value lead");
  refused({ toTier: { x: "lead" } }, "toTier.x", "unknown value lead");
  refused({ pick: "lead" }, "pick", "unknown value lead");
  refused({ rank: "mid" }, "rank", "unknown value mid");
  assert.equal(decodePin(pin({ either: "lead" })).either, "lead");
});

test("in this file's reader of another package's class a key the coded id lacks is `no entry <key>`, whatever the owner's mode (CODEGEN.md §2.8, §5.8)", () => {
  const grant = (extra) => ({ grant: { tier: "gold", ...extra } });
  assert.equal(decodePin(pin(grant({ more: ["tin"] }))).grant.more[0], "tin");
  refused(grant({ tier: "lead" }), "grant.tier", "no entry lead");
  refused(grant({ maybe: "lead" }), "grant.maybe", "no entry lead");
  refused(grant({ more: ["lead"] }), "grant.more[0]", "no entry lead");
  refused(grant({ grid: [["lead"]] }), "grant.grid[0][0]", "no entry lead");
  refused(grant({ byTier: { lead: 1 } }), "grant.byTier.lead", "no entry lead");
  refused(grant({ toTier: { x: "lead" } }), "grant.toTier.x", "no entry lead");
  const hold = (extra) => ({ hold: { rank: "high", ...extra } });
  assert.equal(decodePin(pin(hold({ byRank: { low: 2 } }))).hold.byRank.get("low"), 2);
  refused(hold({ rank: "mid" }), "hold.rank", "no entry mid");
  refused(hold({ more: ["mid"] }), "hold.more[0]", "no entry mid");
  refused(hold({ byRank: { mid: 1 } }), "hold.byRank.mid", "no entry mid");
});
