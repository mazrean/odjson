# AGENTS.md

Single source of truth for coding-agent instructions in this repository.
`CLAUDE.md` contains only `@AGENTS.md`; any other client-specific instruction
file (`GEMINI.md`, `.cursor/rules`, …) must point here rather than duplicate
this content.

## What odjson is

odjson is a CLI code generator that accelerates JSON encoding/decoding in Go.

A struct's field tags tell odjson, at compile time, exactly which JSON fields
are acceptable. From that it generates dedicated, reflection-free code for each
struct:

- `MarshalJSONTo` / `UnmarshalJSONFrom` (`encoding/json/v2` interfaces)
- `MarshalJSON` / `UnmarshalJSON` (`encoding/json` v1 interfaces)

Those four methods are the **entire** generated API surface **by default**.
Everything a caller reaches goes through the standard interfaces, so an
unchanged `json.Marshal` / `json.Unmarshal` picks the generated codec up, and
deleting the generated file undoes all of it. "Keep using the standard
library, and take it off whenever you like" is the product, and that is what
an invocation without flags must keep producing: never emit a second entry
point unasked.

`-direct` is the opt-in that adds one, per struct type `T`: package level
`MarshalT(v *T) ([]byte, error)`, `AppendT(dst []byte, v *T) ([]byte, error)`
and `UnmarshalT(data []byte, v *T) error`, spelled `marshalT` / `appendT` /
`unmarshalT` for an unexported `T` so the functions are exactly as reachable
as the type they serve. It **adds** to the four methods rather than replacing
them, and it defaults to **false**. What it buys is the call overhead of
`encoding/json` — the interface dispatch, the option decoding, the buffer
handover — and, because it never touches `odjsonrt/direct.go`, that speed also
survives `-tags odjson_safe` and a Go minor the direct path has not been
verified against. What it costs is the thing the default stance protects:
call sites that no longer compile once the generated file is deleted. Say so
when documenting it.

**In `README.md` and `README.ja.md` it gets one row of the flag table and
nothing else** — no section, no chart, no example. An unchanged `json.Marshal`
over `encoding/json/v2` is how odjson is meant to be used, and the README is
where that is established; a second entry point given a section of its own
there reads as a second recommended way in. The full treatment — the
signatures, the semantics, the measurements, the chart — lives in
`docs/internals.md`. Do not re-expand it into the READMEs.

**Measured** (`bench/direct`, identical bytes, one row per process): against
`encoding/json`, `UnmarshalT` was −66% on all three payloads while v1's flags
kept `UnmarshalJSONFrom` off the direct path; since the Go 1.28 round they do
not, and a short run on go1.27.3 reads −47% / −42% / −59%. Against `encoding/json/v2`, which already takes that route,
only the entry point is left — a flat 50–140 ns, so `twitter` is level
(p=0.394) and `small` is −24%. `AppendT` into a caller's buffer is
1.8×–2.7× with no allocation at all, and is the encode story; `MarshalT` and
`json/v2`'s `Marshal` both pay the same result copy. **A `-direct` encode row
must be quoted from a per-process run**: in one `go test -bench .` the
`odjson-direct` rows come last, on a churned heap, which moves them about 5%.
`-escape-html` is worth another 18 µs on `twitter`, so `gen`'s `json-v2` row
is not a like-for-like baseline and `bench/direct` exists to be one.

The functions follow **`encoding/json/v2`'s semantics** — they call the very
`odjsonAppend` and `odjsonParseV2` the v2 methods call — so `-case-insensitive`
does not reach them. Under the default `-escape-html` the encoder writes
`odjsonrt.ModeV2HTML`, which makes `MarshalT` byte for byte what an
`encoding/json` `Marshal` of the same value produces; `internal/testfixture/direct`
pins exactly that, and pins `UnmarshalT` against `encoding/json/v2`'s
`Unmarshal` on twenty documents, rejections included. Changing the mode or the
`strict` argument breaks those oracles, which is the point of them.

**Positioning** (measured, see `bench/`): the target is `encoding/json/v2`
(2.6-4.6x faster on all six measurements: encode and decode of sonic's own
`twitter`, `medium` and `small` inputs) and `encoding/json` (3.3-3.7x on
the three encodes, since the direct path learned v1's coder flags, and
1.2-1.7x on the three decodes, as measured on go1.27.1; the Go 1.28 round put
those on the direct path too and reads 2.1-2.4x on go1.28rc1, see "The Go 1.28
round" in `docs/internals.md`). `github.com/bytedance/sonic` and
`github.com/goccy/go-json` honour the v1 interfaces too and the generated code
is correct under them, but odjson does **not** make them faster: it wins only
sonic's small unmarshal row (1.19x in `bench/ab`; sonic's medium unmarshal
is 1.00x) and none of go-json's since v0.11.1, and `bench/floor` proves why
the rest cannot be won rather than asserting it: with a
`MarshalJSON` that costs nothing, sonic still spends 105us on the twitter
payload against 113us for its own path, and go-json 379us against 194us,
because sonic validates and go-json compacts whatever a marshaler returns.
On the decode side the floor is the skip-and-validate pass they make before
calling `UnmarshalJSON`: 277us and 245us on twitter, against their own 523us
and 403us, so the generated decoder would have to decode that document 2.1x
faster than sonic's JIT, or 2.6x faster than go-json, to break even there.
Do not re-open either question without re-running `bench/floor` and
`bench/ab`. In `README.md` those two
libraries are
**comparison baselines only** — their "with odjson" columns stay out of the
tables. **go-json v0.11.1 (September 2026) rewrote its decoder** — AVX2
structure scan, one-pass numbers — and the claim that json/v2 + odjson
*beats* it on all six is not one to make: the encodes are 1.95x / 1.34x /
1.37x (twitter / medium / small; 2.01x / 1.47x / 1.39x in `bench/ab`), and
the decodes read 1.07x / 1.04x / 1.04x in the tables and 1.10x / 1.08x /
**1.12x** in `bench/ab`, so state them as **level, with odjson a few
percent ahead on all three (8-12% in one process)**, never as a win by the
tables' method. The `small` decode was 0.94x before the round's `small`
sitting; what is left there is `encoding/json/v2`'s own entry point, some
50 ns heavier than go-json's on a 530 ns row (58 ns of json/v2 before and
after the method, plus odjson's 18 against go-json's 23), which the
generated code cannot reach (see "The small payload against go-json" and
"What `encoding/json/v2`'s entry costs, line by line" in
`docs/internals.md`: four changes to json/v2 itself, prototyped with
`-overlay`, would take 19 of them), so the row cannot read more than about
1.10x by the tables' method while that entry stands, and `-direct`'s
`UnmarshalT` is the entry point that is clearly ahead on it (394 vs 550
ns, 1.40x).
sonic is still beaten on all six. Its encode margins are two numbers
rather than one: the tables read 1.17x / 1.32x / 1.07x on the twitter /
medium / small encodes, `bench/ab` reads 1.16x / 1.42x / 1.07x, so state
the encode side as **at least 1.16x on twitter, 1.32x on medium and 1.07x
on small**, the weaker method per row — the small encode is inside the
suite's run-to-run drift. The decodes are 1.39x / 1.75x / 1.93x (1.48x /
1.84x / 2.10x in `bench/ab`). Tables and `bench/ab` last re-measured
2026-09-30 on `perf/decode-round5` at `286bdb4` with go-json v0.11.1, in
one sitting; `bench/floor` and `bench/shapes` earlier the same day at
`ea59374` — except `bench/shapes`' gen-against-plain table, which has no
third-party column and stays at 2026-09-13 / `7d57f14`, and the
`odjson_safe` figures, from the same 2026-09-13 run; re-measure before
restating any of it.

Six more libraries sit in the tables and the chart as **baselines only**,
added 2026-09-14: `json-iterator/go` (as
`ConfigCompatibleWithStandardLibrary`), `segmentio/encoding/json` and
`wI2L/jettison` (encode only) honour the v1 interfaces, so they are hosts —
`bench/gen` and `bench/ab` carry rows for them so that
`TestGeneratedMatchesReflection` proves the routing — but the chart and the
tables show them as they ship, from `bench/plain`, like sonic and go-json.
`mailru/easyjson` and `francoispqt/gojay` are code generators and get a
package each, `bench/easyjson` (easyjson's own generator, run by `go
generate`, with `-no_std_marshalers`) and `bench/gojay` (hand-written,
because gojay's generator rejects `interface{}` fields); `minio/simdjson-go`
parses into a tape and has no struct decoder, so `bench/plain/simdjson.go`
walks the tape into the types by hand, and the row is that parse plus that
walk, not the parse alone. Each of the three hand-written or foreign-generated
codecs has a parity test against `encoding/json`; keep it green before
quoting the row. None of the six is a target: nothing in odjson is tuned
against them, and a "with odjson" column for any of them stays out.
`sugawarayuuta/sonnet` is measured too (rows in `plain`, `gen` and `ab`)
but **deliberately kept out of the chart and the tables**: it lands
mid-pack among the reflection libraries on every row, so a row for it adds
height without adding a point. Its figures are in `docs/internals.md`; do
not add it to the chart without a reason that was not true on 2026-09-14.

`bench/shapes` carries the same baselines over its 27 shapes, so the
comparison against them can be read past the README's three payloads: the
reflection libraries and `sonic.ConfigStd` on the `plain` declaration,
easyjson on `bench/shapes/easyjson` (its generator, run by `go generate`),
and gojay and simdjson-go on the reference rows only (`twitter`, `small`,
`twitter-compact`), because their code is hand-written per type and the
other 24 shapes would each need a codec of their own; those rows skip with
that reason rather than silently missing. easyjson also has no row for the
two top-level collections (`array-items`, `map-items`): it generates for
struct types. `TestShapes` holds every baseline to `encoding/json`'s reading
of the plain value on every shape. The table is under "The other libraries
on the shapes" in `docs/internals.md`, measured 2026-09-30 on
`perf/decode-round5` at `ea59374` with go-json v0.11.1 (`canada` and `citm`
need `ODJSON_BENCH_CORPUS`, or they skip); re-measure before restating any
of it. That binary is a third reading of the sonic encode question above:
1.17x on `twitter` and 1.05x on `small`, against 1.16x / 1.07x in the
tables and 1.16x / 1.09x in `bench/ab` (on 2026-09-14 it read 1.19x /
1.03x). GC pacing is a first-order term for both (`GOGC=800` moves sonic's
encodes -17..-21% and odjson's -13..-19%); treat the `small` encode over
sonic as level-to-narrow. On
decode, go-json v0.11.1 is ahead of odjson on five of the 27 shapes
(`skip`, `sparse`, the top-level `map-items`, `generic`, `small`), level on
four and behind on 18, after the fifth decode round (`perf/decode-round5`,
"The fifth decode round" in `docs/internals.md`) took back `numbers`,
`text-escaped`, `int-large`, `uint-large` and `float32`; say so rather
than citing only the three payloads.

`-case-insensitive` defaults to **false**, matching json/v2; it only affects
the v1 `UnmarshalJSON` path. The root and `embed` fixtures pass it explicitly,
because their parity oracle is `encoding/json` v1, which folds case.

The byte oriented decoder (`odjsonParse`, behind `UnmarshalJSON`,
the direct path and the whole-value path) matches known member names against
the document's raw bytes, quotes included, before scanning anything, and
decodes bools, integers and simple floats inline; the general runtime parsers
are the fallback and the only thing that produces an error. Anything added to
that decoder has to keep the parity fixtures green, and any new fast path must
decline rather than guess: `internal/testfixture`'s scalar cases cover the
spellings the raw match cannot see.

The json/v2 numbers rest on `odjsonrt/direct.go`, **the direct path**: under
a plain `json.Marshal` / `json.Unmarshal`, from `encoding/json/v2` or
`encoding/json`, the generated methods write into and read from the coder's
own buffer through reflect-computed offsets and `unsafe`, at any depth (a
top-level value, an element of a slice or map, a struct field), because
`jsontext`'s public API charges a floor (347us / 779ns for a marshaler that
costs nothing) and a per-name duplicate check that put 1.3x out of reach (see
"The direct path" and "What the decode side pays" in `docs/internals.md`).
Under `encoding/json`'s flags the encoder writes `odjsonrt.ModeV2HTML`, which
is byte for byte what that call's reformat made of the public path's output;
its decode runs the lenient parsers (`strict` false) over the decoder's
buffer, which is right only because json/v2 validates the whole input before
the first method under those flags — the self test checks that it still does.
It is gated to the Go minor versions it was verified against (1.27, 1.28), checked by type at init, self-tested through json/v2 and
encoding/json before use, and compiled out by `-tags odjson_safe`; every
generated method keeps the public API path as its fallback. **On a new Go minor,
re-verify the layout against `jsontext`'s source and add that minor to
`verifiedGoMinors` in `odjsonrt/direct.go`; never widen it blind.**
`.github/workflows/go-minor.yml` does the mechanical half of that nightly — it
widens the list on a scratch checkout, runs the suite on the new toolchain, and
opens the pull request only if `TestDirectEnabled` proves the direct path came
up rather than falling back. What it cannot do is read the release's `jsontext`
for a field that kept its shape and changed its meaning, so its PR is a draft
and that read is the reviewer's. Anything parsed on the direct path
goes through the `*Strict` runtime parsers, which must reject exactly what
`jsontext` rejects (invalid UTF-8, unpaired surrogates, duplicate names at any
depth); `internal/testfixture/v2parity` is the guard.

The generated `MarshalJSONTo`/`UnmarshalJSONFrom` deliberately follow
`encoding/json/v2`'s semantics rather than `encoding/json`'s (nil slices encode
as `[]`, `omitempty` keeps zero numbers, array lengths are strict, member names
are matched case-sensitively). `odjsonrt.StringMode` is what selects between the
two; it is threaded through every generated `odjsonAppend`. Changing that
threading changes observable output, so `internal/testfixture/v2parity` and
`internal/testfixture/suitev2` must stay green.

**SIMD** (Go 1.28, amd64): `odjsonrt/simd_amd64.go` and `skip_amd64.go`, on
`simd/archsimd`, behind `go1.28 && goexperiment.simdstable && amd64 &&
!odjson_safe`, with `useSIMD` (AVX2) and `useSIMD512` chosen at run time and
`simd_none.go` as the stub everywhere else. The rules that keep them honest:

- A kernel finishes or hands back; it never reports an error. The scalar code
  judges again from the start, so messages and offsets have one source, and it
  stays complete: it is what 1.27, arm64 and `odjson_safe` run.
- A new kernel needs a `TestSIMD*` case against the scalar code under every
  tier, short inputs included: a two byte string is what broke the first
  version, and only the exhaustive case saw it.
- `archsimd` names the CPU feature of every method, and some for 256 bit
  vectors need AVX-512 (moving a 16 bit mask into a register does). A
  development machine that has it will not tell; `TestSIMDNeedsOnlyAVX2`
  does, from the disassembly.
- Do not branch on a length that a document's strings straddle, and check
  `bench/shapes` rather than the three payloads alone: that is where such a
  branch showed (`page-*`, up to 11% slower at the same instruction count).
- `go.mod` stays at `go 1.27`: raising it would force 1.28 on every importer.

1.28 was verified on **rc1**. When 1.28.0 is out, diff its `encoding/json`
against rc1's and move the CI leg to it; `go-minor.yml` will not do it, since
the minor is already in the gate. `bench/`'s sonic rows cannot be measured on
1.28 until sonic supports it (it falls back to `encoding/json`), so the
comparison tables stay on 1.27 and `TestGeneratedMatchesReflection` and
`TestShapes` fail there for sonic.

Generation strategy:

- **Marshal**: direct struct-field-to-bytes appends (same idea as
  `sapphi-red/json-constantiater`).
- **Unmarshal**: a specialised parser per struct that streams straight into
  the struct's fields, with no reflection and no intermediate map. Each
  struct gets two more decoders for `UnmarshalJSONFrom`:
  `odjsonParseFrom` drives the `jsontext.Decoder` member by member, and
  `odjsonParseV2` parses a byte slice under json/v2's semantics (null
  zeroes, arrays are strict, names are case sensitive). Its `strict`
  argument says whether those bytes still need json/v2's checks: `true` on
  the direct path, where nothing has looked at them, `false` when they came
  out of the decoder, which has already applied whatever options the caller
  passed. Never check again in the second case; that refuses what
  `AllowDuplicateNames` or `AllowInvalidUTF8` (and so every `encoding/json`
  call) explicitly allowed, and `TestLenientOptionsReachTheFallback` in
  `internal/testfixture/v2parity` guards it. `odjsonrt.WholeValue` picks
  between the two decoders per value at runtime: small values are read
  whole, large ones are driven token by token.

## Repository layout

Three Go modules:

| Path       | Module                            | Purpose                                        |
| ---------- | --------------------------------- | ---------------------------------------------- |
| `.` (root) | `github.com/mazrean/odjson`       | `package main` — the `odjson` CLI + `odjsonrt` |
| `bench/`   | `github.com/mazrean/odjson/bench` | Benchmarks against the comparison libraries    |
| `tools/`   | `github.com/mazrean/odjson/tools` | `lint` and `apicompat` (see Tooling)           |

Both nested modules exist to keep dependencies **out of the root module's
graph**, because everything in it is downloaded by anyone who depends on
odjson. Neither imports the root module, so neither needs a `replace`
directive — which is what keeps `go install github.com/mazrean/odjson@latest`
working (`go help install`: it refuses a module whose `go.mod` carries
replace directives). Never add a benchmark-only or tool-only dependency to
the root `go.mod`.

`go.work` at the repository root joins `.` and `./tools`, which is what makes
`go tool lint` and `go tool apicompat` resolve from the root even though the
`tool` directives live in `tools/go.mod`. It is committed deliberately,
against the usual advice not to: a workspace is never seen by `go install
github.com/mazrean/odjson@latest`, nor by anyone importing `odjsonrt`, so it
costs consumers nothing and saves every contributor from writing it by hand.

`bench/go.work` (`use .`) exists because a root `go.work` makes every nested
module directory it does not `use` fail with "directory prefix . does not
contain modules listed in go.work"; its own one-line workspace is what keeps
`cd bench && go test` working. Both `go.work.sum` files are committed
alongside their `go.work`, for the same reason `go.sum` is. `bench/` is kept out of the root workspace on
purpose: in a workspace MVS runs over the union of every `use`d module, so
`sonic`'s requirements would start choosing versions for root builds and
tests.

Within the root module:

- `main.go` at the **repository root** is the CLI entry point. There is no
  `cmd/odjson` directory. The built binary is named `odjson`.
- `odjsonrt/` — `github.com/mazrean/odjson/odjsonrt`, the runtime support
  package that generated code imports. It is part of the root module and is a
  public API surface: treat breaking changes to it as breaking changes to the
  project.
- `internal/` — generator implementation, not part of the public API:
  `analyzer` (go/packages loading and encoding/json's field promotion rules),
  `codegen` (builds the file as a `go/ast` tree and prints it; `emit.go`
  explains how statements get the positions that drive the printer's
  layout), `generate` (the driver), and `testfixture`,
  whose sub-packages each pin one area against `encoding/json`: the root
  package covers every scalar and composite field shape, `embed` covers field
  promotion and conflict resolution, `fallback` covers what the generator hands
  back to reflection, `crosspkg` covers types imported from another package,
  `suite` runs the JSON Test Suite through generated decoders,
  `withmethods` covers a minimal type reached through every library,
  `unexported` covers the default type selection, which takes unexported
  struct types too, and `direct` covers `-direct`, pinning the generated
  functions against `encoding/json`'s `Marshal` and `encoding/json/v2`'s
  `Unmarshal` on the very same types — which is the only claim `-direct`
  makes, so it needs no `plain` twin.

  Because the generated methods are what `encoding/json` now calls, the parity
  oracle cannot be `json.Marshal` on the fixture type itself. Each affected
  fixture declares its types a second time in a sibling `plain` package that
  odjson never runs on, and `plainref.Of` reads a value as that twin;
  `plainref.SameLayout`, asserted by a `TestSameLayout` in each fixture, is
  what keeps the two declarations from drifting. Where no field type carries a
  generated codec (`fallback`, `crosspkg`) a locally defined type is enough
  and no `plain` package exists; `unexported` does the same, its wrapper's
  oracle reaching the generated codec of the very type whose parity the
  fixture pins standalone. Parity tests call `MarshalJSON` /
  `UnmarshalJSON` directly, because `json.Marshal` would reach the v2 methods
  and their v2 semantics instead.

Every fixture's generated file is committed, and `internal/generate`'s tests
regenerate each one and fail on any difference. Regenerate with
`go generate ./...` from the repo root (and again from `bench/` — a separate
module, whose `gen`, `shapes/gen` and `direct` packages each carry a
directive — `direct`'s is `-direct -escape-html=false`, deliberately — and
whose `easyjson` and `shapes/easyjson` packages carry one that runs
easyjson's generator instead) whenever the generator changes.
- `docs/internals.md` — the measurement record and the implementation detail
  behind `README.md`'s summary: the public API ceiling, the direct path, what
  the decode side pays, the v1/v2 semantics table, and why sonic and go-json
  cannot be sped up. `README.md` stays short and links here; anything measured
  and rejected belongs in this file rather than being deleted.

`bench/` is a separate module on purpose: benchmarking pulls in `sonic`,
`goccy/go-json` and friends, and those must never become dependencies of the
root module. `tools/` is separate for the same reason: it pulls in
`staticcheck` and `golang.org/x/exp`, which nobody who merely uses odjson
should have to download.

The CLI version is read from `runtime/debug.ReadBuildInfo()`. Do **not**
introduce `-X`/`ldflags` version injection, and do not disable `-buildvcs`.

## Tooling

- Build/generate tools are managed with the Go 1.24+ `tool` directive. Do
  **not** create or reinstate a `tools.go` file.
- Those `tool` directives live in **`tools/go.mod`**, not in the root one, and
  the root `go.work` is what lets `go tool lint` / `go tool apicompat` still
  be typed from the repository root. The root `go.mod` must **never** regain a
  `tool` line: that is the exact change that puts `staticcheck` and
  `golang.org/x/exp` back into the graph of everyone who imports `odjsonrt`.
- To add a tool, add its package under `tools/` and a `tool` line to
  `tools/go.mod`. To add or bump a tool dependency, edit `tools/go.mod` —
  never the root one.
- CLI tool versions are pinned in `mise.toml` at the repository root
  (Go toolchain, `gopls`, `goreleaser`, `gh`, …). The coding-agent CLI itself
  is not pinned there.
- `gopls` backs the gopls MCP server; keep its pin in `mise.toml`.

## Linting

- `tools/lint` is a single linter binary combining the `go vet` analyzer suite
  (`golang.org/x/tools/go/analysis/suite/vet`) with `modernize`
  (`golang.org/x/tools/go/analysis/passes/modernize`), `staticcheck` and
  `stylecheck`, via `multichecker`. Analyzers that staticcheck marks
  non-default are skipped, matching upstream staticcheck defaults.
- `modernize.Suite` is added directly, **not** `suite/fix.Suite`: the latter
  also carries `buildtag` and `hostport`, which `vet.Suite` already has, and
  `multichecker` rejects duplicate analyzer names. Its fixes are the ones
  upstream considers unambiguously safe, so `go tool lint -fix` is the normal
  way to clear them — but never on a generated file: `internal/generate`'s
  tests regenerate and diff, so a modernize finding inside an `odjson_gen.go`
  means the **emitter** in `internal/codegen` has to change, followed by
  `go generate ./...` from the root and from `bench/`. The generated code
  may use anything the root module's `go` directive allows, because a consumer
  cannot import `odjsonrt` from a module with a lower one.
- Run it from the repository root:

  ```sh
  go tool lint ./... ./tools/...
  ```

  `./...` resolves to the root module only, even in workspace mode, so
  `./tools/...` is what also lints the tools themselves. Both patterns are
  needed; neither implies the other.
- Do **not** pin or introduce `golangci-lint`. `tools/lint` is the canonical
  linter.
- Lint failures are blockers before commit.

## API compatibility

- `tools/apicompat/` compares one package between two checkouts with
  `golang.org/x/exp/apidiff` and exits non-zero on an **incompatible** change.
  Compatible additions are never printed: a gate that reports them is a gate
  people learn to ignore.

  ```sh
  go tool apicompat -base /path/to/base-checkout github.com/mazrean/odjson/odjsonrt
  ```

- **`odjsonrt` is the surface that matters.** Generated files import it, so an
  incompatible change there breaks every tree that has already run the
  generator — including trees whose owners will not regenerate before
  upgrading. The root package is `package main` and has nothing to break.
- It lives in the `tools` module, so `golang.org/x/exp` stays out of the root
  module's graph; `go tool apicompat` reaches it through the root `go.work`.
- CI (`.github/workflows/ci.yml`, the `apicompat` job) compares against the
  PR's base commit — **not** against `<module>@latest`, which is what
  `mazrean/kessoku` does and which odjson cannot do until it has a release
  tag. Once tags exist, a push to `main` compares against the newest one; until
  then that path emits a `::notice` and skips.
- On a breaking change the job fails and writes the diff to its job summary.
  It deliberately does **not** comment: `bench.yml` already comments as
  `github-actions[bot]` and edits its own last comment, and a second bot
  comment would become the one it edits. kessoku comments here because it is
  the only bot on its PRs.

## CI

Four workflows, all under `.github/workflows/`:

- `ci.yml` — build and test (on `go.mod`'s Go and on 1.28), lint, the `apicompat` gate, and a compile-only pass
  over the `bench/` module.
- `bench.yml` — runs `bench/plain`, `bench/gen`, `bench/easyjson` and
  `bench/gojay` on the PR head, renders the
  README's chart from those numbers (`go run ./chart -input …`), and comments
  the image on the PR. **Those numbers are not the README's**: a shared
  two-core runner is much noisier than the machine `README.md` and
  `docs/internals.md` quote, so the chart's footer names the runner and the
  comment carries the raw `go test` output. Never restate a CI figure as a
  measured claim — re-run locally first.

  `bench/chart` draws two charts, picked with `-chart`: `readme` (the default,
  written to `docs/assets/bench-{light,dark}.svg`, which is what CI renders)
  and `direct` (`docs/assets/direct-{light,dark}.svg`, `bench/direct`'s
  numbers). Adding a third means one more `chartDef`, not a second renderer.
  A change to the renderer must leave the README's two SVGs **byte
  identical** unless the README's numbers themselves changed; regenerate and
  `cmp` before committing.

  The PNGs go on an orphan `bench-images` branch, one directory per PR head
  commit, and the comment links them as
  `github.com/<repo>/blob/bench-images/…?raw=true`. That branch is generated
  output — never merge from it, and never add to it by hand.

  Every other way in is closed, so do not "simplify" this back into one of
  them:

  - `raw.githubusercontent.com` is a cookie-less host. While odjson is
    private it answers 404 without a signed token, and a token cannot go in a
    comment. `github.com` carries the reader's own session instead, and GitHub
    does not route its own domains through the camo image proxy — checked with
    `POST /markdown`, which returns those `src` attributes unrewritten. The
    `blob` form keeps working if odjson opens up.
  - `gh pr comment --attach` uploads to GitHub's own attachment host, which
    would need no branch at all, but only under a **user** token: the Actions
    token is server-to-server and gh rejects it with `unsupported
    authentication type`. It would also need a `gh` newer than the runner
    image ships, and it rewrites `![alt](path)` and only that — an HTML `src=`
    is left untouched, and so is a path carrying a `#gh-dark-mode-only`
    fragment, so `<picture>` would cost a second pass. All three were tried.
  - GitHub strips `data:` URIs, and a workflow artifact has no URL of its own.

  PNG rather than the README's SVG, because GitHub serves SVG as `text/plain`,
  which `<img>` will not render.

  The comment itself is one `gh pr comment --edit-last --create-if-none`, so
  there is no script to maintain — which is also why `apicompat` reports
  through its job summary instead of commenting.
- `go-minor.yml` — nightly (and on demand), watches `go.dev/dl/?mode=json` for
  a new Go minor and proposes the widened direct-path gate. It is the only
  workflow that writes to the repository outside a release: it pushes
  `chore/direct-go1.N` and opens a **draft** PR, or files an issue when the
  verification fails. Both are deduplicated by listing what already exists —
  a closed PR and an open issue each stop the nightly run, so **closing the
  issue is what re-arms it**. Everything it touches is inside this repository,
  so it uses the job's own `GITHUB_TOKEN` rather than borrowing release.yml's
  GitHub App — that App exists to reach `homebrew-tap`, and nothing here leaves
  odjson. The one repository setting it needs is *Settings > Actions > General
  > "Allow GitHub Actions to create and approve pull requests"*. In exchange
  the PR arrives with **no checks**, because nothing a `GITHUB_TOKEN` does
  starts another workflow run; the evidence is the workflow run itself, which
  is a superset of what `ci.yml` could have said, since `ci.yml` builds from
  `go.mod` and would have tested the old minor. Do not reach for the App to
  "fix" that — weigh it against a `ci.yml` matrix, which fixes the real gap.
- `release.yml` — GoReleaser, on a `vX.Y.Z` tag.
- `renovate.yml` — **self-hosted** Renovate, Saturday 00:00 JST (`0 15 * * 5`,
  since GitHub reads cron in UTC) plus `workflow_dispatch`. There is no
  Mend-hosted app on this repository: the bot is this workflow, running as a
  GitHub App whose `APP_ID` / `APP_PRIVATE_KEY` live in a **`Renovatebot`**
  environment. That environment must carry **no required reviewers and no wait
  timer** — a scheduled run has nobody to approve it — which is also why it is
  not `release.yml`'s `Release`. See "Dependency updates".

`bench.yml` is skipped for PRs from forks, whose token can neither push nor
comment.

## Dependency updates

Repository configuration is `.github/renovate.json5`; the options Renovate only
accepts globally live in `renovate.yml` as `RENOVATE_*` variables. The `json5`
form is deliberate — the reasoning below has to sit next to the rules it
explains.

**Renovate has no `go.work` support**: it neither reads the file nor writes
`go.work.sum` (renovatebot/renovate#23359, #37653). Three modules and two
workspaces make that worth spelling out, and each claim here was measured
against this tree on go1.27.1:

- `postUpdateOptions: ["gomodTidy"]` is safe. `go mod tidy` is idempotent in
  all three modules with the workspace active, and `cd bench && go mod tidy` is
  unmoved by a change to the root module — so `gomodTidyAll` is not needed.
- A stale `go.work.sum` does **not** break CI: the go command writes the
  entries it needs on the next build, even under the default `-mod=readonly`.
  What it does is let the committed file drift, so a `postUpgradeTasks` chain
  (`go work sync`, `go mod tidy`, `go -C tools mod tidy`, `go -C bench work
  sync`) puts it back. The chain is a no-op on a clean tree.
- `go work sync` writes the workspace-selected version into each `use`d
  module's `go.mod`, and that is the point: in a workspace MVS runs over the
  union of `.` and `./tools`, so a bump landing in `tools/go.mod` alone already
  changes what the root module builds against. It only ever *raises* a
  requirement, so it cannot revert the bump Renovate just made.
- Do **not** switch to `postUpdateOptions: ["gomodMassage"]` for `bench/`'s
  `replace github.com/mazrean/odjson => ../`. It comments the replace out
  before running `go`, which leaves `go get` fetching the placeholder
  `v0.0.0-00010101000000-000000000000` from the proxy, where it does not exist.
- A `mise.toml` `go` minor/major bump needs a tick on the dependency dashboard,
  because odjson's direct path is gated to the Go minor it was verified against
  and an unattended bump would switch it off silently. Match it with
  `matchDepNames: ["go"]`: the mise manager's packageName for it is
  `golang/go`, so a `matchPackageNames: ["go"]` rule would never fire.

Validate a change to the config before pushing it:

```sh
npx --yes --package renovate -- renovate-config-validator --strict --no-global \
  .github/renovate.json5
```

## Testing

```sh
go test -v ./...      # local
go test -race ./...   # CI, and before anything that will be released
```

- Tests live next to the code in `*_test.go`; prefer table-driven cases.
- Generated code should be checked against a reference implementation
  (`encoding/json` at minimum).
- `odjsonrt/testdata/JSONTestSuite/` holds a JSON conformance corpus available
  for parser tests.

## Dependency injection

If compile-time DI is needed, use [`mazrean/kessoku`](https://github.com/mazrean/kessoku)
(added to the `tool` directive in **`tools/go.mod`**, never the root one,
invoked via `//go:generate go tool kessoku $GOFILE`). Do not introduce
`google/wire`.

## Spec-driven development

- New specs live under `specs/`. The legacy `.kiro/specs/` layout is
  deprecated, as are `cc-sdd` and `github/spec-kit`.
- Use the `writing-feature-spec`, `writing-technical-design`,
  `writing-implementation-tasks` and `writing-project-constitution` skills.

## Commits

- Conventional Commits, via the `committing-code` skill.
- Keep commits atomic.
- Never bypass hooks (`--no-verify`) without explicit authorization.
- Release tags are `vX.Y.Z`; pushing one triggers `.github/workflows/release.yml`.
  The tagged tree must be clean, otherwise the toolchain stamps the version as
  `+dirty`.

## Shared skills

Reusable, cross-repo skills belong in `mazrean/agent-skills`; per-stack
standards belong in `mazrean/apm-plackage/<stack>`. Do not add them to this
repo.

## Browser automation

Use the Playwright CLI plus the Playwright Agent Skill. Do not register a
Playwright MCP server.
