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

// uv composes a uvarint from its bytes as binUv does, by additions and products.
function uv(bytes) {
  let x = 0;
  let mul = 1;
  for (const b of bytes) {
    x += (b & 0x7f) * mul;
    mul *= 128;
  }
  return x;
}

// varint is the uvarint bytes of u.
function varint(u) {
  const out = [];
  do {
    out.push((u % 128) + (u >= 128 ? 128 : 0));
    u = Math.floor(u / 128);
  } while (u > 0);
  return out;
}

const dv = new DataView(new ArrayBuffer(8));
const utf8 = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true });

// text is a string of n UTF-8 bytes read as binStr reads it (String.fromCharCode up to 32 ASCII bytes, else the
// decoder), its bytes from unit: an ASCII letter, a two-byte string's ASCII with one non-Latin-1 character last, or
// three-byte characters.
function text(unit) {
  const bytes = new TextEncoder().encode(unit(n));
  if (bytes.length <= 32 && bytes.every((b) => b < 0x80)) return String.fromCharCode.apply(null, bytes);
  return utf8.decode(bytes);
}
const ascii = (k) => "abcdefghijklmnopqrstuvwxyz".repeat(Math.ceil(k / 26) + 1).slice(0, k);
let seq = 0;

// The shapes: binArray's array of exactly n elements, frozen; a CanonMap of n entries; an object literal of n
// properties, frozen, as a record's reader writes it; binLookup's Object.fromEntries of n keys; a copied row, the
// spread of a literal of n properties after its id and retired; arrays of n floats read by DataView, of n integers
// past 2^30 composed as binUv composes them, of n bigints as binIntBig makes them; a record holding an integer
// past 2^30 zigzag-decoded as binInt decodes it, or a float (n its value's offset); a record holding a String of n
// UTF-8 bytes, ASCII, two-byte (ASCII and one non-Latin-1 character) or of three-byte characters.
const scalars = (read) => () => {
  const out = new Array(n);
  for (let i = 0; i < n; i++) out[i] = read(i);
  return Object.freeze(out);
};
const shapes = {
  floats: scalars((i) => {
    dv.setFloat64(0, i + 0.25 + (seq++ % 7), true);
    return dv.getFloat64(0, true);
  }),
  ints: scalars((i) => uv(varint(2 ** 30 + i + (seq++ % 7)))),
  bigints: scalars((i) => BigInt(uv(varint(i + (seq++ % 7))))),
  intField: () => {
    const u = uv(varint(2 * (2 ** 30 + n + (seq++ % 7))));
    return Object.freeze({ x: u % 2 === 0 ? u / 2 : -(u + 1) / 2 });
  },
  floatField: () => {
    dv.setFloat64(0, n + 0.25 + (seq++ % 7), true);
    return Object.freeze({ x: dv.getFloat64(0, true) });
  },
  ascii: () => Object.freeze({ x: text((k) => ascii(k - 1) + String.fromCharCode(97 + (seq++ % 26))) }),
  twoByte: () => Object.freeze({ x: text((k) => ascii(k - 3) + String.fromCharCode(97 + (seq++ % 26)) + "Ω") }),
  threeByte: () => Object.freeze({ x: text((k) => String.fromCharCode(0x4e00 + (seq++ % 512)).repeat(k / 3)) }),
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
