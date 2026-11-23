# IR-MATH: IMPLEMENTATION-PLAN §4.5 text (held for the landing; from the builder's report)

- In `type ExportFn struct`, after `Vectors`:
  `    BigInt  bool             // @ts(bigint) on the fn: TypeScript holds its own integer and Duration positions as bigints, whatever its Kind; its own stored results get no E8101, a record it holds keeps its fields' flags (DECISIONS 540, 581; §4 review rule)`
- In the Float-widths comment, replace "floor, ceil, round and Int take a widened argument; sqrt and pow stay E9001."
  with: "floor, ceil, round and Int take a widened argument; sqrt has T and its argument at one width; pow widens a
  Float32 x."
- New comment lines:
  `// Builtin gains BuiltinSqrt, BuiltinPow, BuiltinBitAnd, BuiltinBitOr, BuiltinBitXor, BuiltinBitNot, BuiltinShiftLeft, BuiltinShiftRight`
  `//   (DECISIONS 532, 537; §4 review rule): pow's Args are a Float and an Int, T Float (a Float exponent is E9001 realExponent, never a Call);`
  `//   the bit functions take Int arguments to an Int T; bitAnd, bitOr and bitXor two or more, which each generator nests left to right.`
