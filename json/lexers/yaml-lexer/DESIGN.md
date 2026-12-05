# Design notes — YAML lexer (`YL`)

This document explains how `YL` turns a YAML document into the JSON-compatible token stream of
`json/lexers/token.T`, which decisions belong here and which belong to
[`go-openapi/go-yaml`](https://github.com/go-openapi/go-yaml), and how the package is meant to
be maintained. The user-facing summary is in [README.md](README.md); this is the "why".

`YL` is a **thin mapping layer**. go-yaml decides what a YAML document is worth in JSON;
this package converts that answer into the token type the JSON lexers share.

## 1. Guiding principles

- **One output contract: the JSON lexer's token stream.** A consumer cannot tell whether a
  token came from `L` (JSON) or `YL` (YAML). That contract lets the whole `json/lexers` stack —
  documents, validators, codegen — accept YAML for free. It is enforced, not aspirational:
  a differential test asserts `YL(json) == L(json)` including `IndentLevel` over a JSON
  corpus, and the fuzzer asserts it for arbitrary inputs both lexers accept.
- **Decide nothing go-yaml already decides.** Which spellings are numbers, what a tag makes of
  its node, what an alias names, what a `<<` folds, which documents have no JSON form — all
  of that is `codec.ToJSONTokens`. Re-deriving any of it here is how a projection layer drifts
  from the library it projects.
- **Security is explicit.** Alias expansion is inlining, so a small document can fan out into
  an exponential number of tokens. The circuit breakers are opt-in and belong here, because
  they bound what this package produces.

## 2. Layering

```
[]byte  /  io.Reader ──io.ReadAll──►  l.data ──stripBOM──►  src
                                                             │
                                                             ▼
                          codec.ToJSONTokens(src, parser.WithMergeKeys()).OneDocument()
                                                             │  iter.Seq[codec.JSONToken]
                                                             ▼
                              build(): map kind, copy position, enforce breakers   (build.go)
                                                             │  []emit{tok, off, line, col, lvl}
                                                             ▼
                 NextToken() indexes the slice   ·   Tokens() ranges it            (lexer.go)
                                                             │
                                  per served token: updatePointer(tok)             (pointer.go, opt-in)
```

The whole document is converted up front into a slice of tokens, and `NextToken` / `Tokens`
then serve from it.

**Why materialise?** The producer is a push iterator and `lexers.Lexer` is a pull API, so
something has to bridge them. Materialising decouples the two and makes `Offset` /
`IndentLevel` / `Line` / `Column` / `JSONPointer` trivially consistent with the token just
returned. It costs the slice, which is the memory that remains after the port. Removing it
means resolving the push/pull mismatch — deliberately parked, since the layers underneath are
still moving.

## 3. Relationship to the JSON lexer

`YL` targets the **semantic** lexer `L`, not the verbatim `VL`:

- **Values are decoded.** go-yaml hands over decoded scalar text; `String` and `Key` tokens
  carry it directly, as `L` (which unescapes as it scans) would.
- **Separators are always elided.** `L` elides `:` and `,` by default; `YL` never emits them.
  An object is `{ key value key value }`, an array `[ value value ]`. Unlike `L` this is not
  an option, and the reason is worth keeping: consumers index by the *value* tokens — JSON
  pointer, position, colour by kind — and YAML's separators do not map onto JSON's. A block
  `-` has no JSON counterpart, so emitting it would need either a new delimiter kind in the
  shared `token` package, a JSON-side change for a YAML-only need, or a `Comma` whose
  `String()` reports the wrong character.
- **`IndentLevel` matches `L`'s convention.** Openers and interior tokens sit at the
  container's level; a **closing** `}` / `]` reports the *enclosing* level, because `L` pops
  the container before emitting the closer. go-yaml's `JSONTokens.Depth` already pops that
  way, so the level is copied rather than computed.

There is deliberately **no verbatim `YL`**.

## 4. What this package still decides

Four things, and nothing else:

1. **The kind mapping.** `jsonToken` turns a `codec.JSONToken` into a `token.T`. Nine kinds in,
   nine out.
2. **The position.** go-yaml reports a 0-based byte offset into the source it was given, and a
   1-based line and character column. `stripBOM` took the mark off before parsing, so its three
   bytes and its one column go back on here.
3. **The circuit breakers.** `WithMaxTokens`, `WithMaxValueBytes` and `WithMaxContainerStack`
   are checked as each token is appended. They bound what this package produces, so they live
   here rather than in the converter.
4. **The error names.** `convertError` maps what go-yaml refused onto the sentinels a caller
   branches on.

## 5. Errors

go-yaml reports what it refused and where. `convertError` names it:

| go-yaml | this package |
|---|---|
| `errors.ErrUnknownAnchor` | `ErrUnknownAnchor` |
| `errors.ErrRecursiveAlias` | `ErrAliasCycle` |
| `ErrNotJSON`, *several documents* | `ErrMultipleDocuments` |
| `ErrNotJSON`, *cycle* | `ErrAliasCycle` |
| `ErrNotJSON`, *cannot be a JSON key* | `ErrComplexKey` |
| `ErrNotJSON`, *no number for* | `ErrUnsupportedScalar` |
| anything else | `parseError`, wrapping the original |

⚠️ The `ErrNotJSON` family is told apart by message, because go-yaml gives one sentinel to
every document JSON has no spelling for and puts the reason in the text.
`TestConvertErrorNamesEachRefusal` pins one document per row, so a change in go-yaml's wording
fails here rather than quietly collapsing two refusals into `parseError`.

The original error is wrapped, so the position and the wording it carries survive.
`ErrInvalidNumber` and `ErrUnsupportedNode` are deprecated: they belonged to the in-house
number normalisation and the AST walk, and nothing produces them now.

## 6. Positions

go-yaml's offsets address bytes directly, so this package reconstructs nothing. The previous
engine reported a 1-based **rune** index that also lost one per preceding comment line, and
about 45 lines here existed to derive a byte offset from the line and column instead. All of
it went.

Two properties a consumer may rely on, both held by tests:

- `src[Offset()]` is the token's first byte, for every token including the `null` an empty
  document reads as;
- the stream is **non-decreasing** in position. A block collection's opener stands at its own
  first token and its closer at the last token it encloses, and an alias reports where the
  alias stands rather than where its anchor was declared, so nothing runs backwards.

## 7. Security and robustness

- **Circuit breakers** — depth, single-scalar size and total token count, all off by default
  and all worth setting for untrusted YAML. `WithMaxTokens` is the only one that bounds alias
  fan-out.
- **No `recover`.** The previous engine panicked on some malformed input and this package
  wrapped the call to survive it. go-yaml is fuzzed and does not, so the wrapper went.
- **Buffer aliasing** — `NewWithBytes` does not copy. A token's value is either a window into
  the source or a string the scanner built, so it stays readable for as long as the source
  does. `Reset` drops the reference so a pooled lexer never pins caller memory.

## 8. Testing

- **`lexer_test.go`** — golden YAML→token cases, the **JSON-subset differential**
  (`YL(json) == L(json)`, token **and** `IndentLevel`), the error conditions, and the
  `WithMaxTokens` breaker.
- **`conformance_test.go`** — the YAML Test Suite, with two ledgers: `conformanceXFail` for
  cases whose token stream diverges, and `testdata/conformance_recorded.golden` for the
  accept/reject verdict on cases with no JSON to compare against. Both are two-way ratchets —
  a case that starts *or* stops diverging fails the run.
- **`position_test.go`, `bom_test.go`** — the position properties above, and where a byte
  order mark may stand.
- **`fuzz_test.go`** (`FuzzYL`) — per input: no panic, bounded budget, no buffer mutation,
  determinism, reset-equivalence, well-formed-on-accept (a pushdown grammar check) and the
  JSON-subset differential. It found four defects in go-yaml during the port, three of them
  through the well-formedness check.
- **`zz_bench_test.go`** — throughput and allocation over the corpus, flow and block, plus the
  price of `WithJSONPointer`.

## 9. Map of the source

| File | Responsibility |
|---|---|
| `lexer.go` | `YL` type, constructors, `NextToken`/`Tokens`, position accessors, `Reset*`, `lexers.Lexer` conformance. |
| `build.go` | The conversion: drive `codec.ToJSONTokens`, map kinds, copy positions, enforce the breakers, name the errors. |
| `source.go` | `stripBOM`, and the byte count it puts back on reported positions. |
| `options.go` | The four options. |
| `errors.go` | The sentinels and the wrappers. |
| `pointer.go` | The opt-in RFC 6901 tracker, driven purely by token kinds. |
| `pools.go` | Borrow/redeem for a pooled lexer. |
| `testdata/workloads/` | The corpus written as block-style YAML, for the benchmarks. |

## 10. Maintenance playbook

- **A mapping decision changed?** Almost every one of them belongs to go-yaml now. Check
  whether `codec.ToJSON` gives the same answer: if it does, the decision is the converter's
  and the change belongs there; if it does not, the two have drifted and that is a defect in
  go-yaml, not a thing to work around here.
- **Adding an option** — a field on `options`, a `With…` constructor, and enforcement in
  `appendToken` or in the call to `ToJSONTokens`.
- **Bumping go-yaml** — re-run the fuzzer
  (`go test -run '^$' -fuzz FuzzYL -fuzztime 60s`). Its job is precisely to catch a change in
  go-yaml's tokenizing, number typing or escaping that would break the JSON-subset contract.
  Then re-run the benchmarks: the numbers in README.md are quoted against a named engine
  version and go stale silently.
- **The pointer is tracked twice**, once here and once in go-yaml's `JSONTokens.Path`. It is
  measured at about 1% of the bytes a lex allocates and no measurable time, and the two cannot
  be merged while this package materialises the stream. Left as it is deliberately.
