// BINARY.md §7, CODEGEN.md §8.3 (TestTSRetainedBound): the heap a reader retains once it returns, against its bound:
// `node --expose-gc binretained.js <module> <opener> <file> <bound>` opens the file's bytes with the module's
// opener, reads every row, keeps the value, and prints `<retained> <n> <S>`: process.memoryUsage().heapUsed after two
// gc() calls, less before, the file's byte count and the module's <v>AllocPerByte.
import { readFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const [module, opener, file, bound] = process.argv.slice(2);
const m = await import(pathToFileURL(module).href);
const bytes = new Uint8Array(readFileSync(file));
globalThis.gc();
globalThis.gc();
const before = process.memoryUsage().heapUsed;
const value = m[opener](bytes);
if (typeof value.attach === "function") void value.all;
globalThis.keep = value;
globalThis.gc();
globalThis.gc();
console.log(process.memoryUsage().heapUsed - before, bytes.length, m[bound]);
