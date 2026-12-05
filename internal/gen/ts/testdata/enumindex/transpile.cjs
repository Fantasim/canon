// node transpile.cjs <typescript.js> <in.ts> <out.js>: the module in.ts as ES2020 JavaScript, without type-checking
// it (enumindex_test.go: tsc's checker takes minutes on the driver's two 40,000-member unions). A syntax error fails.
const fs = require("node:fs");

const [typescript, input, output] = process.argv.slice(2);
const ts = require(typescript);
const res = ts.transpileModule(fs.readFileSync(input, "utf8"), {
  compilerOptions: { target: ts.ScriptTarget.ES2020, module: ts.ModuleKind.ES2020 },
  fileName: input,
  reportDiagnostics: true,
});
if (res.diagnostics.length > 0) {
  for (const d of res.diagnostics) console.error(ts.flattenDiagnosticMessageText(d.messageText, "\n"));
  process.exit(1);
}
fs.writeFileSync(output, res.outputText);
