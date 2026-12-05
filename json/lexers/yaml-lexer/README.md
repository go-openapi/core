# YAML lexer

A lexer that reads **YAML** and emits the **same JSON-compatible token stream** as the
[default JSON lexer](../default-lexer), so every consumer built on `json/lexers` (the
`json.Document` builder, validators, code generators) works on YAML sources unchanged.

It reads the document with [`go-openapi/go-yaml`](https://github.com/go-openapi/go-yaml),
whose `codec.ToJSONTokens` hands over the JSON a YAML document holds the same values as, one
token at a time as the parse reaches it. This package maps those to `token.T`, copies the
position, and enforces the circuit breakers.

```go
l := lexer.NewWithBytes([]byte("a: 1\nb: [true, null]"))
for tok := range l.Tokens() {
    // {  key"a"  number"1"  key"b"  [  bool(true)  null  ]  }
}
if !l.Ok() { /* l.Err() */ }
```

## What it is (and is not)

1. **Same tokens as the JSON lexer.** The output is the exact stream the semantic JSON lexer
   `L` produces for the equivalent JSON — object/array delimiters, keys and scalar values,
   with `:` and `,` **always elided**. `IndentLevel()` matches `L` too. A differential test
   asserts `YL(json) == L(json)` over a JSON corpus, and the fuzzer asserts it for arbitrary
   inputs both lexers accept.

2. **Semantic only.** String and key values are decoded. There is **no verbatim variant**:
   round-tripping YAML from tokens alone — comments, tags, block-vs-flow style, anchors — is
   a different problem and out of scope here.

3. **Numbers keep the digits the document wrote**, wherever JSON spells the number the same
   way, so a value JSON carries whole is not rounded on the way through:
   `0.1234567890123456789012345` arrives with all of its digits. A spelling JSON has no
   production for is converted rather than copied — see the table below.

4. **YAML 1.2, with merge keys.** Scalars resolve under the 1.2 core schema. `WithMergeKeys`
   is passed to the parser so a bare `<<` still folds, which 1.1 defines and 1.2 does not;
   reading the whole document as 1.1 to get that would take `0100` as 64 and `yes` as true
   with it.

5. **Buffered, not streaming.** An `io.Reader` is read in full before parsing, so wrapping it
   with a buffered reader gains nothing.

## Options

| Option | Effect |
|---|---|
| `WithMaxContainerStack(n)` | Circuit breaker on nesting depth. |
| `WithMaxValueBytes(n)` | Circuit breaker on the size of a single scalar. |
| `WithMaxTokens(n)` | Circuit breaker on the total token count — the **billion-laughs** defense for alias expansion. Neither of the two above bounds exponential fan-out; this does. |
| `WithJSONPointer(true)` | Track the RFC 6901 pointer of the current token, exposed as an [`expressions.Pointer`](../../expressions) via `JSONPointer()`. Off by default; costs about 1% of the bytes a lex allocates and no measurable time. |

The lexer implements `json/lexers.Lexer` and is poolable (`Reset` / `ResetWithBytes` /
`ResetWithReader`).

## YAML → JSON mapping decisions

go-yaml settles most of these and this package inherits the answer; the reasoning is in
**[DESIGN.md](DESIGN.md)**.

| construct | what a token stream gets |
|---|---|
| **Numbers** | the source digits where JSON spells the number the same way; `0x1F` → `31`; `.5` → `0.5`; `5.` → `5.0`; `-0` keeps its sign |
| **1.1-only integers** | `0b101` and `1_000` resolve to no 1.2 type and stand as strings; `012` is the decimal 12, not octal 10 |
| **Anchors and aliases** | expanded inline, at the position the **alias** stands; a cycle is refused by the parser |
| **Merge keys `<<`** | folded into the mapping. An own key beats a merged one and an earlier merge beats a later one; the merged members arrive **after** the mapping's own |
| **Tags** | the eight scalar-type tags say what the value is: `!!int "3"` → `3`, `!!float 12` → `12.0`, `!!str 1` → `"1"`, `!!timestamp 2001-12-14` → the RFC 3339 instant, `!!binary aGVsbG8=` → the array `[104,101,108,108,111]`. `!!seq`, `!!map`, `!!set`, `!!omap` and any tag an application defines are stripped and the node emitted |
| **Duplicate keys** | refused, naming both positions: *mapping key "a" already defined at [1:1]* |
| **Multiple documents** | refused — a JSON token stream has one root |
| **`.inf` / `-.inf` / `.nan`** | refused — JSON has no number for them |
| **Non-string keys** | scalar keys become their string form (`123:` → key `"123"`); a collection key is refused |
| **Empty document** | one `null` token, at line 1 column 1 |
| **A byte order mark** | stripped at the start of the stream; refused inside a line, where the grammar puts no such character |

## Caveats

- **`Offset` is not the same quantity as `L.Offset`.** `YL.Offset` is the 0-based byte offset
  at which the token *starts*, so `src[Offset()]` is its first byte. The JSON lexer's
  `L.Offset` is a consumption cursor pointing *past* the token it just returned. Code moving
  between the two must not keep the same arithmetic.
- **A block collection's delimiters have no characters to point at.** Its opener reports the
  collection's own first token — the `-` of a block sequence, the first key of a block
  mapping — and its closer the last token it encloses. Order positions by *non-decreasing*,
  not strictly increasing. Flow-style `{}` and `[]` report their own real characters.
- **A tagged scalar reports a column one short of its offset.** `!!str k` gives `k` offset 6,
  which is right, and column 6, where `k` is the seventh character. The offset is the one to
  slice with. Filed against go-yaml.
- **Parse time.** Bound untrusted input with `io.LimitReader`, `WithMaxContainerStack` and
  `WithMaxTokens`.

## Performance

Measured on an AMD Ryzen 7 5800X with `-count=6`, against the previous
[`goccy/go-yaml`](https://github.com/goccy/go-yaml) engine, over the block-style corpus in
`testdata/workloads` (`go test -run '^$' -bench BenchmarkYL -benchmem`):

| | sec/op | throughput | B/op | allocs/op |
|---|---|---|---|---|
| canada_geometry | -35.0% | +53.9% | -70.4% | -96.8% |
| citm_catalog | -19.8% | +25.0% | -71.8% | -96.4% |
| golang_source | -31.7% | +46.5% | -77.0% | -95.6% |
| twitter_status | -28.5% | +39.9% | -74.2% | -96.0% |
| geomean | **-29.0%** | **+40.9%** | **-73.5%** | **-96.2%** |

Every row at `p<=0.004`, `n=6`. Bytes and allocations do not vary between runs; times vary
by up to ±20% with machine load. One document separates the two by more than a factor: the
minified `citm_catalog`, one long flow collection, took the old engine 16.0 s and takes this
one about 75 ms.

`BenchmarkYLPointer` prices `WithJSONPointer` separately, and `BenchmarkYLCorpus` reads the
JSON corpus as YAML so both engines see identical bytes.

## Design

For the layering, what this package keeps and what go-yaml decides, the error mapping and the
security model, see the companion **[DESIGN.md](DESIGN.md)**.
