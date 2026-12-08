// ADR-0028 §8 D4, BINARY.md §7 (TestTSHeapBounds): the V8 heap bytes one shape a binary reader keeps costs, built as
// the runtime builds it: `node --expose-gc binheap.js <shape> <n> <reps>` builds it reps times after a warm-up, keeps
// every copy, and prints `<shape> <n> <bytes>`: process.memoryUsage().heapUsed after two gc() calls, less before, over
// reps.
class CanonMap extends Map {
  constructor(entries) {
    super();
    for (const [k, v] of entries) super.set(k, v);
    Object.freeze(this);
  }
}

const [shape, nText, repsText] = process.argv.slice(2);
const n = Number(nText);
const reps = Number(repsText);
const held = Object.freeze({});
const names = Array.from({ length: n }, (_, i) => "k" + i);
const literal = new Function("v", "return Object.freeze({ " + names.map((k) => k + ": v").join(", ") + " });");

// The shapes: binArray's array of exactly n elements, frozen; a CanonMap of n entries; an object literal of n
// properties, frozen, as a record's reader writes it; binLookup's Object.fromEntries of n keys; a copied row, the
// spread of a literal of n properties after its id and retired.
const shapes = {
  array: () => {
    const out = new Array(n);
    for (let i = 0; i < n; i++) out[i] = held;
    return Object.freeze(out);
  },
  map: () => new CanonMap(names.map((k) => [k, held])),
  literal: () => literal(held),
  fromEntries: () => Object.freeze(Object.fromEntries(names.map((k) => [k, held]))),
  spread: () => Object.freeze({ id: "x", retired: false, ...literal(held) }),
};

const make = shapes[shape];
globalThis.keep = new Array(reps).fill(null);
for (let i = 0; i < Math.min(reps, 3000); i++) make();
globalThis.gc();
globalThis.gc();
const before = process.memoryUsage().heapUsed;
for (let i = 0; i < reps; i++) globalThis.keep[i] = make();
globalThis.gc();
globalThis.gc();
console.log(shape, n, (process.memoryUsage().heapUsed - before) / reps);
