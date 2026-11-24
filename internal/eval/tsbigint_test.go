package eval_test

import (
	"context"
	"testing"

	"github.com/fantasim/canonlang/internal/diag"
	"github.com/fantasim/canonlang/internal/eval"
	"github.com/fantasim/canonlang/internal/value"
)

// bigFrames holds fns with @ts(bigint) and plain ones crossing into them and out of them, over
// integers and Durations past TypeScript's safe range (2^60 = 1_152_921_504_606_846_976).
const bigFrames = `/// Bigint frames.
package wallet

/// A receipt.
record Receipt {
  /// An amount: a number in TypeScript.
  amount: Int(0..)
  /// The exact amount: a bigint in TypeScript.
  exact: Int @ts(bigint)
}

/// A note.
record Note {
  /// Its count: a number in TypeScript.
  n: Int
}

/// A wallet.
record Wallet {
  /// A balance: a number in TypeScript.
  balance: Int
  /// A total: a bigint in TypeScript.
  total: Int @ts(bigint)
  /// A slip.
  slip: Receipt
  /// A note.
  note: Note
  /// A spare note.
  spare: Note?
  /// A bonus.
  bonus: Int?

  /// 1 when the bonus is there, else x.
  export fn hasBonus(self, x: Int) -> Int { return if bonus != none { 1 } else { x } }

  /// 1 when the spare note's count is there, else x.
  export fn hasSpareN(self, x: Int) -> Int { return if spare?.n != none { 1 } else { x } }

  /// 1 when the bonus is there, else x.
  @ts(bigint)
  export fn bigHasBonus(self, x: Int) -> Int { return if bonus != none { 1 } else { x } }

  /// 1 when the spare note's count is there, else x.
  @ts(bigint)
  export fn bigHasSpareN(self, x: Int) -> Int { return if spare?.n != none { 1 } else { x } }

  /// balance times two, precomputed.
  export fn doubled(self) -> Int { return balance * 2 }

  /// total times three, precomputed.
  @ts(bigint)
  export fn tripled(self) -> Int { return total * 3 }

  /// doubled plus x.
  @ts(bigint)
  export fn viaDoubled(self, x: Int) -> Int { return doubled() + x }

  /// tripled plus x.
  @ts(bigint)
  export fn viaTripled(self, x: Int) -> Int { return tripled() + x }

  /// The note, copied, when x is positive; else a note of x.
  export fn noted(self, x: Int) -> Note { return if x > 0 { note } else { { n: x } } }

  /// 1 when the wallet holds a spare note, else x.
  export fn spared(self, x: Int) -> Int { return if spare != none { 1 } else { x } }

  /// balance times x, divided by x.
  @ts(bigint)
  export fn scaled(self, x: Int) -> Int { return balance * x / x }

  /// total plus x.
  @ts(bigint)
  export fn grown(self, x: Int) -> Int { return total + x }

  /// The slip, copied, when x is positive; else a receipt of x.
  @ts(bigint)
  export fn copied(self, x: Int) -> Receipt { return if x > 0 { slip } else { { amount: 0, exact: x } } }
}

/// A wallet whose slip's amount is past the safe range.
let farWallet: Wallet = { balance: 1_099_511_627_776, total: 1_152_921_504_606_846_976, slip: { amount: 1_152_921_504_606_846_976, exact: 1_152_921_504_606_846_976 }, note: { n: 1_152_921_504_606_846_976 }, spare: { n: 1_152_921_504_606_846_976 }, bonus: 1_152_921_504_606_846_976 }

/// A wallet whose balance is past the safe range.
let deepWallet: Wallet = { balance: 1_152_921_504_606_846_976, total: 1, slip: { amount: 1, exact: 1 }, note: { n: 1 }, spare: none, bonus: none }

/// A wallet whose slip's amount is safe.
let nearWallet: Wallet = { balance: 1, total: 1, slip: { amount: 5, exact: 1_152_921_504_606_846_976 }, note: { n: 5 }, spare: none, bonus: none }

/// a plus b, a an Int8.
export fn narrow(a: Int8, b: Int) -> Int { return a + b }

/// narrow of a and b times b: each argument crosses into numbers where it is written.
@ts(bigint)
export fn viaNarrow(a: Int, b: Int) -> Int { return narrow(a, b * b) }

/// x times y, divided by z.
@ts(bigint)
export fn mulDiv(x: Int, y: Int, z: Int) -> Int { return x * y / z }

/// x itself, in numbers.
export fn keep(x: Int) -> Int { return x }

/// keep of x: a bigint argument into a number fn.
@ts(bigint)
export fn keepOf(x: Int) -> Int { return keep(x) }

/// mulDiv of x, y and z: a number caller of a bigint fn.
export fn viaBig(x: Int, y: Int, z: Int) -> Int { return mulDiv(x, y, z) }

/// mulDiv of x times y, 1 and 1: a bigint argument into a bigint fn.
@ts(bigint)
export fn bigToBig(x: Int, y: Int) -> Int { return mulDiv(x * y, 1, 1) }

/// d times n, divided by n.
@ts(bigint)
export fn stretch(d: Duration, n: Int) -> Duration { return d * n / n }

/// d times n, divided by n, in numbers.
export fn stretchNum(d: Duration, n: Int) -> Duration { return d * n / n }

/// n plus 2^60: a lookup with @ts(bigint).
@ts(bigint)
export fn tier(n: Int(0..=3)) -> Int { return n + 1_152_921_504_606_846_976 }

/// n plus one: a lookup without it.
export fn step(n: Int(0..=3)) -> Int { return n + 1 }

/// tier of n when x is positive, else x: a bigint lookup's result into a number fn.
export fn viaTier(n: Int(0..=3), x: Int) -> Int { return if x > 0 { tier(n) } else { x } }

/// tier of x, minus 2^60: a bigint argument into a bigint lookup.
@ts(bigint)
export fn bigTier(x: Int) -> Int { return tier(x) - 1_152_921_504_606_846_976 }

/// step of x: a bigint argument into a number lookup.
@ts(bigint)
export fn bigStep(x: Int) -> Int { return step(x) }

/// A receipt of x: an amount and an exact one.
@ts(bigint)
export fn wrap(x: Int) -> Receipt { return { amount: x, exact: x } }

/// A receipt of x: the exact amount only.
@ts(bigint)
export fn wrapExact(x: Int) -> Receipt { return { amount: 1, exact: x } }
`

// Powers of two the cases compute with (pow30, pow40 and pow60 are vector_test.go's), and bigFrames' package.
const (
	pow10    = 1 << 10
	pow20    = 1 << 20
	pow50    = 1 << 50
	walletPk = "wallet"
)

// bigTarget is a call of bigFrames: fn, a method of owner when set, on the let recv when set.
type bigTarget struct {
	owner, fn, recv string
	args            []value.Value
}

// bigCase is one vector of bigFrames, then its native and TS outcomes.
type bigCase struct {
	name string
	bigTarget
	want, tsWant int64
	code, tsCode diag.Code
}

// CONFORMANCE.md §4, ADR-0027 §11.1, DECISIONS 540 (D-TSBIGFN): a bigint fn computes exactly in TS mode; only its crossings with numbers are E8303.
func TestVectorBigintFrames(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "wallet/wallet.canon", bigFrames)
	overflow := diag.E4101.Def().Code
	for _, c := range []bigCase{
		{name: "an intermediate past 2^53: exact", bigTarget: bigTarget{fn: "mulDiv", args: ints(pow40, pow20, pow10)}, want: pow50, tsWant: pow50},
		{name: "INT64_MAX inputs: the int64 expectation", bigTarget: bigTarget{fn: "mulDiv", args: ints(intMax, 1, 1)}, want: intMax, tsWant: intMax},
		{name: "INT64_MIN inputs: the int64 overflow", bigTarget: bigTarget{fn: "mulDiv", args: ints(intMin, 1, -1)}, code: overflow, tsCode: overflow},
		{name: "an int64 overflow: the int64 code", bigTarget: bigTarget{fn: "mulDiv", args: ints(intMax, 2, 2)}, code: overflow, tsCode: overflow},
		{name: "a Duration intermediate past 2^53 ms: exact", bigTarget: bigTarget{fn: "stretch", args: []value.Value{duration(pow40), integer(pow20)}}, want: pow40, tsWant: pow40},
		{name: "a Duration overflow: the int64 code", bigTarget: bigTarget{fn: "stretch", args: []value.Value{duration(pow40), integer(intMax)}}, code: overflow, tsCode: overflow},
		{name: "a number frame's Duration intermediate: unsafe", bigTarget: bigTarget{fn: "stretchNum", args: []value.Value{duration(pow40), integer(pow20)}}, want: pow40, tsCode: codeTS},
		{name: "an unsafe argument into a number fn", bigTarget: bigTarget{fn: "keepOf", args: ints(pow60)}, want: pow60, tsCode: codeTS},
		{name: "a safe argument into a number fn", bigTarget: bigTarget{fn: "keepOf", args: ints(maxSafe)}, want: maxSafe, tsWant: maxSafe},
		{name: "an unsafe argument into a bigint fn", bigTarget: bigTarget{fn: "bigToBig", args: ints(pow30, pow30)}, want: pow60, tsWant: pow60},
		{name: "a number caller: an exact bigint callee", bigTarget: bigTarget{fn: "viaBig", args: ints(pow40, pow20, pow10)}, want: pow50, tsWant: pow50},
		{name: "a number caller: an unsafe bigint result", bigTarget: bigTarget{fn: "viaBig", args: ints(pow30, pow30, 1)}, want: pow60, tsCode: codeTS},
		{name: "a number caller: a bigint lookup's unsafe result", bigTarget: bigTarget{fn: "viaTier", args: ints(1, 1)}, want: pow60 + 1, tsCode: codeTS},
		{name: "a bigint lookup at the root: its cell", bigTarget: bigTarget{fn: "tier", args: ints(2)}, want: pow60 + 2, tsWant: pow60 + 2},
		{name: "a bigint lookup at the root: its range", bigTarget: bigTarget{fn: "tier", args: ints(pow60)}, code: codeRange, tsCode: codeRange},
		{name: "an unsafe argument into a bigint lookup: its range", bigTarget: bigTarget{fn: "bigTier", args: ints(pow60)}, code: codeRange, tsCode: codeRange},
		{name: "a bigint lookup's cell into a bigint fn", bigTarget: bigTarget{fn: "bigTier", args: ints(2)}, want: 2, tsWant: 2},
		{name: "an unsafe argument into a number lookup", bigTarget: bigTarget{fn: "bigStep", args: ints(pow60)}, code: codeRange, tsCode: codeTS},
		{name: "a number field read: exact", bigTarget: bigTarget{owner: "Wallet", fn: "scaled", recv: "farWallet", args: ints(pow20)}, want: pow40, tsWant: pow40},
		{name: "an unsafe number field read: a crossing", bigTarget: bigTarget{owner: "Wallet", fn: "scaled", recv: "deepWallet", args: ints(2)}, want: pow60, tsCode: codeTS},
		{name: "an unsafe number precomputed read: a crossing", bigTarget: bigTarget{owner: "Wallet", fn: "viaDoubled", recv: "deepWallet", args: ints(1)}, want: 2*pow60 + 1, tsCode: codeTS},
		{name: "an unsafe bigint precomputed read: exact", bigTarget: bigTarget{owner: "Wallet", fn: "viaTripled", recv: "farWallet", args: ints(1)}, want: 3*pow60 + 1, tsWant: 3*pow60 + 1},
		{name: "a plain fn: an optional Int compared with none is a read", bigTarget: bigTarget{owner: "Wallet", fn: "hasBonus", recv: "farWallet", args: ints(0)}, want: 1, tsCode: codeTS},
		{name: "a plain fn: an optional chain's Int compared with none is a read", bigTarget: bigTarget{owner: "Wallet", fn: "hasSpareN", recv: "farWallet", args: ints(0)}, want: 1, tsCode: codeTS},
		{name: "a bigint fn: an optional Int compared with none is a read", bigTarget: bigTarget{owner: "Wallet", fn: "bigHasBonus", recv: "farWallet", args: ints(0)}, want: 1, tsCode: codeTS},
		{name: "a bigint fn: an optional chain's Int compared with none is a read", bigTarget: bigTarget{owner: "Wallet", fn: "bigHasSpareN", recv: "farWallet", args: ints(0)}, want: 1, tsCode: codeTS},
		{name: "an absent optional Int compared with none", bigTarget: bigTarget{owner: "Wallet", fn: "hasBonus", recv: "nearWallet", args: ints(7)}, want: 7, tsWant: 7},
		{name: "an argument crosses at its site, before the callee's width", bigTarget: bigTarget{fn: "viaNarrow", args: ints(1000, pow30)}, code: diag.E3201.Def().Code, tsCode: codeTS},
		{name: "a safe argument: the callee's width", bigTarget: bigTarget{fn: "viaNarrow", args: ints(1000, 1)}, code: diag.E3201.Def().Code, tsCode: diag.E3201.Def().Code},
		{name: "a presence read of a record holding an unsafe integer", bigTarget: bigTarget{owner: "Wallet", fn: "spared", recv: "farWallet", args: ints(0)}, want: 1, tsWant: 1},
		{name: "a bigint field read: exact", bigTarget: bigTarget{owner: "Wallet", fn: "grown", recv: "farWallet", args: ints(1)}, want: pow60 + 1, tsWant: pow60 + 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			call := bigCall(t, b, c.bigTarget)
			expectOutcome(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap}), c.want, c.code)
			expectOutcome(t, b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap, TS: true}), c.tsWant, c.tsCode)
		})
	}
	assertEmpty(t, b.bags)
}

// receiptCase is one vector of bigFrames returning a record: its TS fields in order, or the TS code.
type receiptCase struct {
	name string
	bigTarget
	fields []int64
	tsCode diag.Code
}

// CONFORMANCE.md §2.6, §4, DECISIONS 540 (D-TSBIGFN), 581: a record keeps its fields' flags; a copy's number leaves are entry reads, a bigint fn's written number field E8303 first.
func TestVectorBigintRecords(t *testing.T) {
	b := buildFiles(t, eval.Options{}, "wallet/wallet.canon", bigFrames)
	for _, c := range []receiptCase{
		{name: "an unsafe amount written", bigTarget: bigTarget{fn: "wrap", args: ints(pow60)}, tsCode: codeTS},
		{name: "an unsafe amount written before its range", bigTarget: bigTarget{fn: "wrap", args: ints(-pow60)}, tsCode: codeTS},
		{name: "a negative safe amount: its range", bigTarget: bigTarget{fn: "wrap", args: ints(-1)}, tsCode: codeRange},
		{name: "a safe amount written", bigTarget: bigTarget{fn: "wrap", args: ints(maxSafe)}, fields: []int64{maxSafe, maxSafe}},
		{name: "an unsafe exact amount written", bigTarget: bigTarget{fn: "wrapExact", args: ints(pow60)}, fields: []int64{1, pow60}},
		{name: "an unsafe amount copied", bigTarget: bigTarget{owner: "Wallet", fn: "copied", recv: "farWallet", args: ints(1)}, tsCode: codeTS},
		{name: "an unsafe exact amount copied", bigTarget: bigTarget{owner: "Wallet", fn: "copied", recv: "nearWallet", args: ints(1)}, fields: []int64{5, pow60}},
		{name: "an unsafe exact amount written beside a copy", bigTarget: bigTarget{owner: "Wallet", fn: "copied", recv: "nearWallet", args: ints(-pow60)}, fields: []int64{0, -pow60}},
		{name: "an unsafe amount copied on the branch not taken", bigTarget: bigTarget{owner: "Wallet", fn: "copied", recv: "farWallet", args: ints(-pow60)}, tsCode: codeTS},
		{name: "a plain fn: an unsafe leaf copied", bigTarget: bigTarget{owner: "Wallet", fn: "noted", recv: "farWallet", args: ints(1)}, tsCode: codeTS},
		{name: "a plain fn: an unsafe leaf on the branch not taken", bigTarget: bigTarget{owner: "Wallet", fn: "noted", recv: "farWallet", args: ints(-1)}, tsCode: codeTS},
		{name: "a plain fn: a safe leaf copied", bigTarget: bigTarget{owner: "Wallet", fn: "noted", recv: "nearWallet", args: ints(1)}, fields: []int64{5}},
	} {
		t.Run(c.name, func(t *testing.T) {
			call := bigCall(t, b, c.bigTarget)
			o := b.ev.Vector(context.Background(), call, eval.VectorMode{Steps: vectorCap, TS: true})
			if c.tsCode != "" || o.Code != "" {
				if o.Code != c.tsCode || o.Exceeded != eval.NoLimit {
					t.Fatalf("outcome %+v, want code %q", o, c.tsCode)
				}
				return
			}
			rec, ok := o.Value.(*value.Record)
			if !ok || len(rec.Fields) != len(c.fields) {
				t.Fatalf("outcome %+v, want %d fields", o, len(c.fields))
			}
			for i, want := range c.fields {
				if got, ok := intOf(rec.Fields[i]); !ok || got != want {
					t.Errorf("field %d = %v, want %d", i, rec.Fields[i], want)
				}
			}
		})
	}
	assertEmpty(t, b.bags)
}

// duration is a Duration argument of ms milliseconds, as conform's candidates hold it.
func duration(ms int64) value.Value {
	return &value.Dur{Ms: ms}
}

// bigCall is the call c names in b.
func bigCall(t *testing.T, b *build, c bigTarget) eval.Call {
	t.Helper()
	var self value.Value
	if c.recv != "" {
		self = b.values[eval.Root{Pkg: walletPk, Name: c.recv}]
	}
	return eval.Call{Fn: fnObj(t, b, walletPk, c.owner, c.fn), Recv: self, Args: c.args}
}
