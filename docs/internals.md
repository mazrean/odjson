# odjson internals

This document holds the measurement work and the implementation detail behind
the summary in the [README](../README.md). It is the evidence for the
positioning claims there: the ceilings that were found, the changes that were
made, and the ones that were tried and rejected. Do not re-open any of these
questions without re-running `bench/ab` and `bench/floor`.

The ratios below come from `bench/ab`, which measures the generated codec, the
reflection baseline and the interface floor in a single process — comparing
them across processes moves the small differences by more than their size. The
measured tables below are the absolute figures from `bench/gen` and
`bench/plain`, and the README's chart is drawn from them.

## The measured tables

These are the absolute figures the README's chart is drawn from — `bench/gen`
against `bench/plain`, `bench/easyjson` and `bench/gojay`, **medians of ten
runs** on an AMD Ryzen 9 7950X, Linux, Go 1.27.1, every odjson row within
±3% per `benchstat` and the other rows too but the ones noted under
"Measurement notes". The tree is the fifth decode round's after its `small`
sitting (`perf/decode-round5` at `286bdb4`, 2026-09-30; see "The small
payload against go-json"), with `goccy/go-json` at **v0.11.1**, the release
that rewrote its decoder; every row in these tables, the baselines
included, comes from that one sitting. `encoding/json` v1's rows are here
rather than in the chart, which is about the `json/v2` story.

| Marshal `twitter` | on its own | with odjson | change |
| --- | --- | --- | --- |
| **encoding/json/v2** | 386 µs | **98 µs** | **3.96× faster** |
| **encoding/json** | 403 µs | **117 µs** | **3.44× faster** |
| sonic | 115 µs | — | |
| go-json | 191 µs | — | |
| json-iterator | 425 µs | — | |
| segmentio | 223 µs | — | |
| jettison | 321 µs | — | |
| easyjson | 430 µs | — | |
| gojay | 397 µs | — | |

| Marshal `medium` | on its own | with odjson | change |
| --- | --- | --- | --- |
| **encoding/json/v2** | 11.86 µs | **2.60 µs** | **4.57× faster** |
| **encoding/json** | 12.02 µs | **3.24 µs** | **3.71× faster** |
| sonic | 3.43 µs | — | |
| go-json | 3.49 µs | — | |
| json-iterator | 9.16 µs | — | |
| segmentio | 4.95 µs | — | |
| jettison | 8.52 µs | — | |
| easyjson | 9.70 µs | — | |
| gojay | 17.41 µs | — | |

| Marshal `small` | on its own | with odjson | change |
| --- | --- | --- | --- |
| **encoding/json/v2** | 1.014 µs | **276 ns** | **3.67× faster** |
| **encoding/json** | 1.011 µs | **311 ns** | **3.25× faster** |
| sonic | 294 ns | — | |
| go-json | 378 ns | — | |
| json-iterator | 582 ns | — | |
| segmentio | 395 ns | — | |
| jettison | 477 ns | — | |
| easyjson | 687 ns | — | |
| gojay | 647 ns | — | |

| Unmarshal `twitter` | on its own | with odjson | change |
| --- | --- | --- | --- |
| **encoding/json/v2** | 1.102 ms | **378 µs** | **2.91× faster** |
| **encoding/json** | 1.511 ms | **1.147 ms** | **1.32× faster** |
| sonic | 524 µs | — | |
| go-json | 405 µs | — | |
| json-iterator | 1.096 ms | — | |
| segmentio | 879 µs | — | |
| simdjson-go | 611 µs | — | |
| easyjson | 1.113 ms | — | |
| gojay | 2.608 ms | — | |

| Unmarshal `medium` | on its own | with odjson | change |
| --- | --- | --- | --- |
| **encoding/json/v2** | 22.05 µs | **8.55 µs** | **2.58× faster** |
| **encoding/json** | 29.02 µs | **24.51 µs** | **1.18× faster** |
| sonic | 14.95 µs | — | |
| go-json | 8.90 µs | — | |
| json-iterator | 22.57 µs | — | |
| segmentio | 17.64 µs | — | |
| simdjson-go | 30.00 µs | — | |
| easyjson | 18.59 µs | — | |
| gojay | 25.83 µs | — | |

| Unmarshal `small` | on its own | with odjson | change |
| --- | --- | --- | --- |
| **encoding/json/v2** | 1.891 µs | **530 ns** | **3.57× faster** |
| **encoding/json** | 2.332 µs | **1.388 µs** | **1.68× faster** |
| sonic | 1.021 µs | — | |
| go-json | 550 ns | — | |
| json-iterator | 1.110 µs | — | |
| segmentio | 1.156 µs | — | |
| simdjson-go | 1.618 µs | — | |
| easyjson | 1.169 µs | — | |
| gojay | 1.070 µs | — | |

The last five rows of each table — json-iterator (as
`ConfigCompatibleWithStandardLibrary`), segmentio/encoding, jettison (an
encoder only), simdjson-go (a parser only, plus the hand-written walk of its
tape into the struct that `bench/plain/simdjson.go` is), easyjson (its
generated code) and gojay (hand-written against its API, since its generator
rejects `interface{}` fields) — are baselines: nothing in odjson is tuned
against them.

`medium` is the 13 KiB document sonic's README benchmarks under that name:
`twitter.json`'s shape at four statuses instead of a hundred, decoded into
the same `TwitterStruct`. It sits where neither the per-call floor that
shapes the `small` rows nor the throughput that shapes the `twitter` rows
dominates on its own, and its ratios land between the two: the `json/v2`
encode is the widest of the three, the `json/v2` decode the narrowest, and
the `encoding/json` decode, which stays on the public API path, is the
narrowest margin on this page at 1.18×.

`encoding/json/v2` gains on all six, and the generated file is the only thing
that changed. `encoding/json` gains on all six too: its encodes on the direct
path, which learned that library's flag word (see "The direct path"), its
decodes through the public API path (see "What the decode side pays"), and
that is the whole of the difference between the two standard library columns.

Against the run quoted here before — the same machine, `perf/decode-round5`
at `ea59374`, earlier on 2026-09-30, the fifth round before its `small`
sitting — the `json/v2` column reads 97 → 98 µs, 2.79 → 2.60 µs,
273 → 276 ns, 390 → 378 µs, 9.18 → 8.55 µs and 581 → 530 ns, and reflection
385 → 386 µs, 11.81 → 11.86 µs, 1.001 → 1.014 µs, 1.090 → 1.102 ms,
22.12 → 22.05 µs and 1.903 → 1.891 µs. None of those differences is itself
a measurement. The sitting's own pooled A/Bs of `bench/gen` against
`334fa15`, four `-randlayout` builds a side, read the `json/v2` `small`
decode **−6.2%** and then −1.7% more for the exact carve, `medium` −4.0%
and `twitter` level, and the `Marshal` `small` rows −6%, which a
regenerated file moves without touching their path (see "Measurement
notes"); the `encoding/json` `twitter` and `medium` decodes read +5.6% and
+4.6% in the first of them, a placement effect bisected under "The small
payload against go-json". Read the **ratios** rather than the differences
across runs everywhere on this page, because the baselines move with them.

Against the libraries people leave the standard library for, that puts
`encoding/json/v2` + odjson:

| | vs go-json | vs sonic |
| --- | --- | --- |
| Marshal `twitter` | **1.95× faster** (98 vs 191 µs) | **1.17× faster** (98 vs 115 µs) |
| Marshal `medium` | **1.34× faster** (2.60 vs 3.49 µs) | **1.32× faster** (2.60 vs 3.43 µs) |
| Marshal `small` | **1.37× faster** (276 vs 378 ns) | 1.07× faster (276 vs 294 ns) |
| Unmarshal `twitter` | 1.07× faster (378 vs 405 µs) | **1.39× faster** (378 vs 524 µs) |
| Unmarshal `medium` | 1.04×, level (8.55 vs 8.90 µs) | **1.75× faster** (8.55 vs 14.95 µs) |
| Unmarshal `small` | 1.04×, level (530 vs 550 ns) | **1.93× faster** (530 vs 1021 ns) |

**go-json v0.11.1 is level with odjson on decode, odjson a few percent
ahead.** Its decoder was rewritten in that release — the structure of a
block is found with AVX2 (`internal/decoder/scan_amd64.s`, a
word-at-a-time fallback elsewhere) and numbers are parsed in the one pass
that reads their digits — and against v0.10.6 it moved 662 → 405 µs,
14.99 → 8.90 µs and 788 → 550 ns on these three decodes, roughly 1.6× /
1.7× / 1.4× in one release, read across sittings. In `bench/ab`, one
process, odjson's decodes read **1.10×, 1.08× and 1.12×** against go-json's
own path; the tables, two binaries, read 1.07×, 1.04× and 1.04×, and the
difference is where each binary puts go-json's rows (550 ns here, 568 in
`bench/ab`'s process, on `small`). So the honest word for all three is
*level*, odjson ahead by the weaker method and by 8–12% in one process —
before the `small` sitting the same rows read 1.03× / 0.96× / 0.94×, with
go-json ahead on the two smaller documents, and what moved them is under
"The small payload against go-json": the parse of `small`'s members went
from 372 ns and five allocations to 294 and none, and what is left between
the two is json/v2's own entry point, some 45 ns heavier than go-json's.
The encodes are odjson's by 1.34×–1.95× (`bench/ab`: 2.01×, 1.47×, 1.39×).
The fifth decode round (see "Measured and rejected") took go-json's lead on
most of the shapes it had led on; before v0.11.1 the same table read
1.44×–2.64× on all six.

Ahead of sonic on all six. `bench/ab`, in one process, puts the encodes at
1.16×, 1.42× and 1.07× and the decodes at 1.48×, 1.84× and 2.10×. The two
methods disagree on the encodes by where the two binaries put each side's
rows, as they always have (see the previous sittings in "Measurement
notes"), and the honest statement of the encode side is the weaker method
on each row: **at least 1.16× on `twitter`, at least 1.32× on `medium` and
at least 1.07× on `small`** — the `small` encode is the narrowest margin
over sonic on the page, and within what two runs of this suite disagree by.

`sonic.Marshal`'s default configuration neither escapes HTML nor validates
UTF-8, so its encode rows are not doing equal work; `sonic.ConfigStd`, which
does both, measures 136 µs, 3.70 µs and 378 ns, and its `twitter` decode 645 µs.

Against the six baselines, in the same run:

| `twitter` / `medium` / `small` | Marshal | Unmarshal |
| --- | --- | --- |
| vs json-iterator | 4.34× / 3.52× / 2.11× | 2.90× / 2.64× / 2.09× |
| vs segmentio/encoding | 2.28× / 1.90× / **1.43×** | 2.33× / 2.06× / 2.18× |
| vs jettison | 3.28× / 3.28× / 1.73× | — |
| vs simdjson-go | — | **1.62×** / 3.51× / 3.05× |
| vs easyjson | 4.39× / 3.73× / 2.49× | 2.94× / 2.17× / 2.21× |
| vs gojay | 4.05× / 6.70× / 2.34× | 6.90× / 3.02× / 2.02× |

Ahead on every row, the narrowest being segmentio's `small` encode and
simdjson-go's `twitter` decode. Two of these deserve a word. easyjson is the
comparison that is like for like — a code generator attaching dedicated
methods to the same types — and it lands at or behind `encoding/json/v2`'s
reflection on this toolchain (430 vs 386 µs on the `twitter` encode, with
3,116 allocations to json/v2's 466, since its writer grows a chunk list),
which is a statement about how far json/v2's reflection has come rather than
about easyjson. simdjson-go's SIMD front end is the fastest way to find the
structure of `twitter.json`, but the row has to build the struct too, and the
walk from its tape — string materialisation, `interface{}` conversion for the
untyped members — costs more than the parse saves: 611 µs against odjson's
378, and on `small`, where there is no structure to find, the per-call cost
of a tape puts it last at 1.62 µs. go-json v0.11.1 is the counterexample
worth setting beside it: SIMD used to find the structure *while* decoding
into the struct, with no tape in between, is what took it level. gojay's
`twitter` decode, 2.61 ms, is what its `interface{}` handling costs — it
hands each such member to `encoding/json` — and the fourteen such fields in
these types are the document's `null`s and its `user_mentions` objects.

One more library is measured and, on purpose, not drawn:
`sugawarayuuta/sonnet`, a drop-in for `encoding/json` written without
`unsafe`, at its latest commit (2023-10; it has no tagged release). In the
same run it encodes `twitter` / `medium` / `small` in 225 µs / 6.18 µs /
715 ns and decodes them in 724 µs / 16.7 µs / 1.18 µs: between go-json and
segmentio on the large encode, last among the encoders on the small one,
between simdjson-go and segmentio on the large decode, behind easyjson and
segmentio on the small one. odjson is 2.30× / 2.38× / 2.59× ahead on the
encodes and 1.92× / 1.95× / 2.22× on the decodes, inside the range the six
rows above already span, which is why it stays out of the chart. As a host
it compacts a marshaler's output the way segmentio does, so `bench/ab` reads
its encodes over generated types 1.4–1.8× slower (and its `medium` encode
6.3×, the `SizeHint` artefact described under "The two third-party
libraries"), its `twitter` decode 1.11× slower, its `medium` decode level
and its `small` decode 1.34× faster.

**On sonic's decodes next to go-json's**: since v0.11.1 go-json decodes
faster than sonic on all three payloads — 405 vs 524 µs, 8.90 vs 14.95 µs,
550 vs 1021 ns — where before it was ahead only on `small`. sonic v1.15.3 on
Go 1.27 amd64 uses its JIT decoder (`internal/decoder/jitdec`; the `compat`
fallback is gated on `go1.28` and `optdec` on an env var), and its per-call
floor is 45 ns on `{}`, so the `small` gap is not a measurement artefact;
the `twitter` one is go-json's new scanner.

## The public API ceiling

The `json/v2` rows in the tables above are what they are because of the direct
path described below: under a plain `json.Marshal` / `json.Unmarshal` the generated method
appends into, or parses out of, the coder's own buffer, the way `json/v2`'s
reflection codec does, and nothing in `jsontext`'s public API runs at all.
Everything that follows in this section is about the public API path, which
is what `encoding/json` call sites and every non-default situation still use.

For a value-driven `MarshalerTo` on that path, `gen = floor + odjson's own
encode`, so the room left for odjson is `plain - floor`:

| | floor | reflection | room | odjson's part | rate the room demands |
| --- | --- | --- | --- | --- | --- |
| `encoding/json` Marshal `twitter` | 320 µs | 410 µs | 89 µs | 92 µs | 2.9 GB/s |
| `encoding/json/v2` Marshal `twitter` | 360 µs | 396 µs | 36 µs | 83 µs | 7.3 GB/s |
| `encoding/json/v2` Marshal `small` | 773 ns | 1.043 µs | 270 ns | 159 ns | — |

(All three rows are measured with the direct path compiled out, by
`-tags odjson_safe`, since under a plain `json.Marshal` — from either standard
library — it never runs the public API path at all. Floor, reflection and
`gen` all come from one `bench/ab` process so the subtraction is meaningful.)

No `MarshalerTo` on the public API can turn the `twitter` rows into 1.3×
wins: a marshaler that costs nothing still measures 360 µs there under
`json/v2`, against reflection divided by 1.3, which is 305 µs. The last
column says the same thing from the other side — sonic's AVX2 and JIT
compiled encoder writes this document at 2.2–2.7 GB/s, so the 7.3 GB/s the
`json/v2` room demands is not a tuning target, it is outside what any Go
encoder does. The `encoding/json` row's 2.9 GB/s is inside sonic's band, so
the rate alone no longer excludes it; what excludes it is that odjson's own
share measures 92 µs against 89 µs of room — the encode round of September
2026 brought those within 3% of each other, and level is not a win — and the
row is moot in any case,
because that call site now takes the direct path (`ModeV2HTML`, see "The
direct path") rather than this one. A token-driven `MarshalerTo` would not pay
the reformat at all, but it pays per member instead, and at this fixture's
density that is no better — see the density note below.

`Marshal small` is the row that *does* fit, and with room to spare since the
encode round: odjson's 162 ns inside 248 ns of room, of which about 32 ns is
the formatting of the three non-integral floats in the fixture (11 ns each on
the short-decimal path described under "Float formatting"; `strconv`'s
shortest formatting, which `json/v2`'s own encoder pays, is 26 ns each). So
the public API path is worth 1.09× on `small`
(`bench/ab` under `-tags odjson_safe`) — a win, but nowhere near the 4.08×
the tables quote, which is the direct path's.

`Unmarshal twitter` was in that list until the generated decoder stopped
consuming unknown members with `Decoder.SkipValue` and started using
`Decoder.ReadValue` instead. The two validate identically — both push an object
namespace and reject duplicate names, including inside a value the target type
never looks at — but `SkipValue` walks the value token by token through the
state machine while `ReadValue` hands it to the raw consumer. On a document
where most members are unknown that was worth a fifth of the decode, and it is
what turned the row from a loss into a win.
`TestDuplicateNamesRejectedLikeJSONV2` in `internal/testfixture/v2parity` is the
guard on that equivalence.

**`encoding/json` gains too.** On Go 1.27 `encoding/json` is implemented on top
of `encoding/json/v2`, so it picks up the generated `MarshalJSONTo` /
`UnmarshalJSONFrom`. Its `Marshal` carries its own flag word (HTML escaping,
legacy error reporting, and so on), which the direct path used to decline, so
an unchanged `json.Marshal` call site was 4% behind reflection on `twitter`
while `json.Unmarshal` was 1.2×–1.6× ahead; the path now recognises that word
and writes `ModeV2HTML` (see "The direct path"), and the encode rows read
**3.45× on both payloads**. The decode rows of the
tables above still measure the public API path, which is what `encoding/json`
took when they were run; since the Go 1.28 round it is on the direct path too
(see "The Go 1.28 round").

**How the `twitter` encode caught sonic, and passed it.** That payload is
dominated by `interface{}` fields, which no amount of code generation can turn
into static field access — odjson falls back to a hand-written `any` encoder
there, while sonic runs JIT-compiled SIMD; what carries the row is that
the generated encoder never looks at a string twice. `json/v2` refuses invalid
UTF-8, and checking that with `utf8.Valid` after scanning a string for escapes
was a second pass over every byte, a fifth of the encode on a document that is
mostly CJK text; the escape scan now stops at the first non-ASCII byte and a
validator settles the run from there, three bytes at a time for the sequences
CJK is made of and by `utf8.DecodeRune` for anything else. Since the encode
round of September 2026 the copy is not a second look either: the scan stores
each word it judges, and the non-ASCII validator stores what it validates, so
a string is read once and written once (see "The encode round"). Member names are
appended in pieces the compiler moves inline rather than through `memmove`,
and no float goes through `strconv`: a short decimal is proven by one
division and anything else by a shortest-digit search whose digits are
written as whole words (see "Float formatting").

On the decode side the same fused validation runs inside the string scanner,
and the rest of the profile is the byte oriented decoder's structure: a
decision tree over byte positions tells a struct's member names apart (a
`User` has a dozen that start with `profile_`, and comparing them in turn
was a `memequal` call each), whitespace after a newline is measured without
a data-dependent branch, and the 176 KiB `retweeted_status` member the struct
does not declare is validated in place — every string for UTF-8 and every
object at every depth for a repeated name, with a 256 bit filter per open
object settling most names without a scan. That skip is a quarter of the
decode and runs at 1.8 GB/s; the typed part runs at about 1 GB/s including
the allocations the target type asks for. On the fully typed `small` payload
odjson is 1.71× ahead of sonic, and on `twitter` 1.34× ahead of it as well.
go-json v0.11.1, whose rewritten decoder finds structure with AVX2, is the
exception: level on `twitter` (1.03×) and `medium`, and 1.06× ahead of
odjson on `small` in the tables, level in `bench/ab` (see "The measured
tables"); against v0.10.6 odjson was 1.46× ahead there.

## What the drop-in path costs, and what was removed

A CPU profile of the drop-in marshal path put **57.6% of the time inside
`jsontext.reformatValue`** — `json/v2` re-parsing the bytes the generated
encoder had just produced — with `utf8.decodeRuneSlow` and `utf8.ValidString`
inside it, validating UTF-8 that odjson had already validated. Four changes
came out of that, all measured:

| change | why it helps |
| --- | --- |
| `MarshalJSONTo` writes in a **stream mode**: no HTML escaping, no UTF-8 validation | `jsontext` does both while reformatting; doing them twice was ~3% of the encode |
| the scratch buffer is a **pooled `*Buffer`**, not a `sync.Pool` of `[]byte` | `Put`ting a slice boxes its header — one allocation per call, 500 of them per encode of a 500-element slice |
| the escape scan is **word-at-a-time** (SWAR over eight bytes) | 14% of the encode was a byte-at-a-time table loop; this cut ~6% off the large payload |
| `UnmarshalJSONFrom` **drives the decoder token by token** on large documents instead of `ReadValue` + reparse | the document was being parsed twice; now it is parsed once, and strings skip odjson's UTF-8 pass because `jsontext` has already made it |

Together those took `encoding/json` from 1.17–1.20× *slower* to
1.08–1.17× *faster*, and `json/v2` from 1.38–1.48× slower to parity on small
documents.

**What is left is not removable through the public API.** `json/v2`'s own
struct encoder calls `xe.Tokens.Last.DisableNamespace()`, appends a precomputed
quoted member name straight into the encoder's buffer, and updates the state
machine inline. None of that is reachable from `jsontext`'s exported surface, so
every `MarshalerTo` pays, per object member, a duplicate-name namespace insert
(20% of the remaining profile) and a whitespace scan (8%) that `json/v2` itself
skips. On top of that, `WriteValue` must validate what it is given, so a
value-driven `MarshalerTo` inherently walks the output twice where reflection
walks it once. On a 616 KiB document that second pass costs about as much as
`json/v2`'s entire reflective encode — which is exactly the residual gap.

A token-driven encoder removes the second pass but pays a per-member cost
instead, so which one wins depends on how many bytes a document carries per
object member. `bench/proto` measures both shapes at two densities: at 16 bytes
per member the token form is 18% slower, at 1600 bytes per member it is 40%
faster. `bench/ab`'s `TestDensity` places the fixtures on that scale — `twitter`
is 255 KiB over 7463 members, or **34 bytes per member**, near the dense end.
Interpolating puts a token-driven encoder at about 1.13× reflection there,
which is where the value-driven form already is. Neither shape wins this
payload, so the simpler one was kept.

## The direct path

`json/v2`'s own codecs never call `WriteValue` or `ReadValue`. They append
into the encoder's buffer, read out of the decoder's buffer, and update the
state machine by hand, through an internal export that the linker refuses to
let any other module reach (`go:linkname` to
`encoding/json/internal.AllowInternalUse` is rejected at link time). The
sections below measure what that costs a `MarshalerTo` / `UnmarshalerFrom`
that stays on the public API: on `twitter`, a floor above reflection divided
by 1.3 for encoding, and a duplicate-name check on every member for decoding.

`odjsonrt/direct.go` reaches the same state without the export. At init it
looks the coder's fields up by name through `reflect`, checks their types,
and learns the option flags of a plain `json.Marshal` / `json.Unmarshal`, from
`encoding/json/v2` and from `encoding/json`, by observing a probe run through
the public API inside the real calls: at the top level, as an array element
and as an object member value, checking each time that the state machine's
entry reads as `jsontext`'s source says (object bit, namespace bits, a count
that the value raises by exactly one). The generated methods then ask
`BeginDirectEncodeMode` / `BeginDirectDecodeMode` whether the situation is one
of the learned ones:

- a **buffered** coder (`json.Marshal` to bytes, `json.Unmarshal` from
  bytes), so nothing has to be flushed or fetched;
- the coder's option flags **equal to one of the two plain calls'**, so no
  indentation or non-default semantics have to be reproduced — and, since
  `json/v2` applies a `,string` or `format` tag to a member's value through
  those same flags, such a member falls back on its own;
- a **value position**: not where an object member name is due, and not a
  namespace `jsontext` has marked invalid.

Depth is not a condition. Under those flags `jsontext`'s rule for one value is
the same everywhere: a `:` before it after a name, a `,` after an earlier
element or member, one more on the innermost entry's count afterwards, and
nothing else in the coder changes. So `BeginDirectEncodeMode` hands back the
buffer with that delimiter already appended, and `BeginDirectDecodeMode` hands
back the input with the offset of the value's first byte — past the
delimiter the decoder's own `PeekKind` consumed when the caller peeked (slice
elements), or past the one it consumes itself otherwise (map values, struct
fields), declining when what it finds is not the delimiter the state calls
for, so that the public path reports the error. A top-level `[]T`,
`map[string]T` or struct holding generated types therefore runs every element
on the direct path; before this the path covered the top-level value only,
and `bench/shapes` measured the loss (`array-items` 0.84×, see below).

When the conditions hold, `MarshalJSONTo` appends the value straight into the
encoder's buffer — under `ModeV2` (json/v2's own escaping, invalid UTF-8
rejected) for a `json/v2` call, under `ModeV2HTML` for an `encoding/json`
one, which is what that call's reformat made of the public path's `ModeStream`
bytes: `<`, `>`, `&`, U+2028 and U+2029 escaped, everything else, an invalid
byte included, as it was, with json/v2's container and omitempty semantics
throughout, since `MarshalJSONTo` has always followed those under either
library. `UnmarshalJSONFrom` parses the decoder's unread input with the byte
oriented `odjsonParseV2`, which validates everything `jsontext` would have:
grammar, UTF-8, unpaired surrogates and duplicate names at every depth. Then
the coder is advanced past the value. Under `encoding/json`
the same parser runs with `strict` false. Its flags allow invalid UTF-8 and
duplicate names, which the strict parsers refuse, but they also have
`json/v2` validate the whole input before it calls the first method
(`CheckNextValue`, from `ReportErrorsWithLegacySemantics`), so there is
nothing left to check; the self test requires that no method runs on an
input that is not a document. `TestV1UnmarshalMatchesReadPath` holds the
result to the public path's. In every other situation — an `io.Writer` / `io.Reader`, any option —
the methods take the public API path documented below, unchanged.

It is guarded three times over: the layout lookup and type checks at init, a
gate on the Go minor version it was verified against (1.27 and 1.28; a newer toolchain gets the public API path until the layout is re-verified), and a self test at
init that runs the direct path through `json/v2` and `encoding/json`, at the
top level and nested in a slice, a map and a struct, and compares its answers
with the public API's, including the refusal of trailing data, truncated and
malformed nested input, and `encoding/json`'s escaping of HTML, U+2028 and
invalid UTF-8. Any failure disables it for the process and names the check
that failed; `odjsonrt.DirectEnabled` reports the outcome, and building with
`-tags odjson_safe` compiles it out. The generated code carries the public API
path in every case, so disabling costs speed and nothing else. The
`BeginDirectEncode` / `BeginDirectDecode` pair that generated code before the
nested path called is kept, top-level only as before, so an older generated
file keeps working against a newer `odjsonrt`.

What it is worth (`bench/ab`, medians of 5): `json/v2` goes from
0.90× / 1.09× / 1.10× / 1.59× to **4.21× / 4.36× / 2.77× / 3.41×** on
Marshal `twitter` / Marshal `small` / Unmarshal `twitter` / Unmarshal `small`,
with one allocation per encode; `encoding/json`, whose encode never had the
path before it learned that library's flag word, goes from
1.01× / 1.30× on the two marshals to **3.64× / 3.99×**. Its unmarshals were
on the public path then, at 1.28× / 1.66×; "The Go 1.28 round" has what
taking them off it is worth.

## What the decode side pays, and what was removed

The decoder has a tax of its own. Every object member name that goes through
`jsontext.Decoder`'s public API — `ReadToken`, `ReadValue`, `SkipValue`, or
the names inside a value read whole — is inserted into a per-object namespace
so that duplicates can be rejected, and that namespace is a linear scan over
the names already seen, so an object with *k* members costs *k²/2* string
comparisons. `json/v2`'s own struct decoder switches it off
(`Tokens.Last.DisableNamespace()`) and tracks the fields it knows in a bitset;
that call sits behind `export`, and the linker refuses a `go:linkname` to
`encoding/json/internal.AllowInternalUse`. On `twitter`, whose `User` objects
carry about forty members each, `objectNamespace.insert` is **19% of the
generated decoder's profile** and 6% of reflection's. Together with the
whitespace scan (10%) and the UTF-8 re-validation of non-ASCII strings (8%),
65% of the generated decode happens inside `ReadValue`, and none of that is
reachable from outside the package.

What was left to odjson was measured and cut, all through `bench/ab`:

| change | why it helps |
| --- | --- |
| **small values are read whole** (`odjsonrt.WholeValue`): when the unread buffer is at most 4 KiB and ends in a closing bracket, one `ReadValue` hands the bytes to a byte oriented decoder that trusts jsontext's validation and follows json/v2's semantics (`odjsonParseV2`) | a call per member costs more than a second scan of a few hundred bytes: `small` went from 1.72 µs to 1.40 µs. On `twitter` the same trade loses (1.19 ms against 1.07 ms), because the second scan walks 350 KiB of indentation and every unknown member again, so large values stay token driven |
| **scalar containers are read whole** even inside a token driven object | `[1,2,3]` is one `ReadValue` and a scan, not seven decoder calls |
| the next kind is read from **`UnreadBuffer`** (`odjsonrt.NextKind`) instead of `PeekKind` | `PeekKind` is a full state machine step whose checks the following `ReadValue` repeats; a peek at the buffer costs a few ns and falls back to `PeekKind` only when a streaming decoder has run dry |
| a **string cache** shared by the whole decode, as `json/v2`'s reflection decoder has | a name or value that recurs is allocated once: 13 → 6 allocations on `small`, 4551 → 2977 on `twitter` |
| scalars are parsed **straight from the `ReadValue` bytes**: integers in one pass over the digits, strings with a single `IndexByte` for the escape check | jsontext has already established the grammar, so re-scanning it was pure overhead |

Those took `json/v2` from parity to **1.36× faster** on the small
decode and to 1.03× on `twitter`, and `encoding/json` from 1.19×
to **1.45×** on the small decode. The ceiling on `twitter` is set by the 65%
above: with odjson's own share at zero, the row would read about 1.35×, and
with its share halved again, which is what remains realistic, about 1.1×.
That ceiling is where the `encoding/json` `twitter` decode now sits — 1.31×
in the tables at the top, 1.29× in `bench/ab` — which is why the decode rounds
that took `json/v2` from 2.15× to 2.85× moved this row only from 1.24× to
1.31×: `json/v2` reads the bytes out of the coder's buffer on the direct path,
while `encoding/json`'s flags keep this one on the public path, against the
ceiling above.

The byte oriented decoder itself — the one behind `UnmarshalJSON`,
the direct path and the whole-value path, so every row above
— was then profiled on `small` and reworked. Its cost was spread thin: a call
per member name, a call per scalar, an allocation per string, and the same
whitespace test several times per value. What was cut, all measured on
`bench/ab`:

| change | why it helps |
| --- | --- |
| **member names are matched against the raw bytes**, quotes included: the generated decoder switches on the byte after the opening quote and compares the candidates as constants, which the compiler turns into word loads | a known name costs one byte switch and one or two compares instead of a scan, a length switch and a `memequal`; an escaped or folded spelling, or an unknown name, falls through to the general path unchanged |
| **bools, integers and floats are decoded inline**: `true`/`false` are word compares, an integer is `odjsonrt.ParseDecimal`, and a float without an exponent whose digits fit the mantissa is one exact division (Clinger's fast path, the same one `strconv` takes after its own scan) | the general parsers stay behind the `else`, so nothing changes for what they reject; a well-formed scalar simply costs no call |
| the **string cache** the json/v2 decoders already had is threaded through this decoder too, and remembers per entry whether it validated the string's UTF-8 | 13 → 6 allocations on `small`; a non-ASCII string that recurs skips its UTF-8 pass, while a decoder run with `AllowInvalidUTF8` can never turn that pass off for anyone else |
| the leading whitespace test is emitted once per member instead of once per fragment; runs of indentation are counted a word at a time (`TrailingZeros64` of the word XOR eight spaces) | one fewer branch per value, and 9% off the whitespace skip on the indented `twitter` document |
| `unquote` copies the runs between escapes whole, validating each run once | an escaped string used to be decoded and re-encoded a rune at a time |

Together those took that decoder from 625 ns to **402 ns** on `small`
and from 553 to 520 µs on `twitter`, and every unmarshal row with
it: `json/v2` from 1.36× to **3.1×** on `small` and to **1.5×** on `twitter`,
`encoding/json` to **1.6×** and **1.2×**, and sonic and go-json from losses
to **1.08×** and **1.02×** on `small` in the same process (re-measured after
the strict skip rework: 1.10× on sonic, and parity at 0.99× on go-json; after
the fused UTF-8 validation and the short-decimal floats, 1.13× and 1.11×; on
the current tree, **1.16×** and **1.09×**).

The whole-value path and the direct path are the reason a generated struct
carries two decoders besides the `encoding/json` one:
`odjsonParseFrom`, which drives the decoder, and `odjsonParseV2`, which parses
bytes under json/v2's rules and rejects what `jsontext` would have. Which one
runs is decided at runtime, per value, by the direct path's checks and then
the buffer test above. A
streaming decoder over an `io.Reader` starts with a 64 byte buffer that rarely
ends in a bracket, so it is driven token by token and keeps its memory bounded;
when a chunk does end in a bracket, `ReadValue` fetches the rest of that value,
which is correct, only buffered rather than streamed.

## What the other shapes say

Everything above was tuned on `twitter` and `small`, so `bench/shapes` asks
whether it generalises: the two fixtures, a compacted `twitter`, 21 synthetic
documents that each change one thing the fixtures hold fixed, and
nativejson-benchmark's `canada.json` and `citm_catalog.json`, gen against
plain in one process. The first run, on 2026-09-11 against the tree as it was
(569737b), found three places where it did not; the fixes that followed are
described after the table.

The table below is kept from a run on 2026-09-13 against `main` at
`7d57f14` — the tree after the canada round. The 2026-09-30 sitting that
re-measured the rest of this page did not replace it: it has no column for
any third-party library, and the paragraphs after it compare it cell by
cell against the tables before it (see "Measurement notes"). Same machine as ever (Ryzen 9 7950X,
Linux, Go 1.27.1), `-count 6` for the two standard libraries and `-count 3`
for sonic and go-json. The ratio is plain over gen, so 2× means the
generated codec halves the time and anything under 1× means it is slower
than reflection. Twenty-two rows of the `-count 6` run fell outside ±3% by
`benchstat` (ten encodes and twelve decodes, on both libraries and both
sides, against six in the previous run on the same idle machine); each was
re-run on its own at `-count 20`, where every one came back inside ±3%
(`text-ascii`'s v2 encode ±4%) and within a few percent of the suite's own
figure — the widest moves were the `text-ascii` v2 encode, 2.83× → 2.65×,
and the `citm` v2 decode, 4.02× → 4.19× — and the re-run figures are the
ones quoted for those rows. A ratio between 0.95× and 1.05× is read as
level.

| shape | v2 Marshal | v2 Unmarshal | v1 Marshal | v1 Unmarshal |
| --- | --- | --- | --- | --- |
| `twitter` (reference) | 4.67× | 2.97× | 3.57× | 1.35× |
| `small` (reference) | 4.37× | 3.59× | 3.90× | 1.66× |
| `twitter-compact` | 4.72× | 2.98× | 3.78× | 1.40× |
| `page-3k` / `page-12k` / `page-100k` | 2.67× / 2.77× / 2.85× | 2.60× / 2.75× / 2.77× | 2.61× / 2.67× / 2.70× | 1.68× / 1.52× / 1.47× |
| `page-12k-indented` | 2.78× | 2.56× | 2.66× | 1.39× |
| `array-items` (`[]Item`) | 2.47× | 2.41× | 2.40× | 1.40× |
| `array-pages` (`[]Page`) | 2.79× | 2.59× | 2.60× | 1.47× |
| `map-items` (`map[string]Item`) | 2.19× | 2.01× | 2.04× | 1.32× |
| `generic` (`any`) | 2.02× | 1.52× | 2.18× | 2.21× |
| `text-ascii` | 2.65× | 2.59× | 1.85× | 1.06× |
| `text-cjk` (as `twitter`) | 1.78× | 2.10× | 1.29× | 1.09× |
| `text-hangul` | 1.60× | 1.84× | 1.06× | 1.11× |
| `text-latin` | 2.13× | 1.91× | 1.34× | 1.07× |
| `text-cyrillic` | 3.36× | 2.68× | 1.78× | 1.06× |
| `text-emoji` | 1.49× | 1.35× | 1.22× | 1.08× |
| `text-escaped` | 2.16× | 1.52× | 1.35× | **0.87×** |
| `unique-strings` | 2.73× | 2.13× | 1.96× | 1.17× |
| `numbers` | 1.51× | 1.91× | 1.52× | 1.16× |
| `floats` (synthetic GeoJSON) | 1.55× | 4.23× | 1.55× | 1.90× |
| `canada` | 1.29× | 4.32× | 1.29× | 2.12× |
| `dense` | 5.36× | 4.05× | 5.30× | 1.45× |
| `sparse` | 11.19× | 2.79× | 8.35× | 1.58× |
| `skip` | — | 1.95× | — | 1.45× |
| `citm` | 4.26× | 4.19× | 4.25× | 1.30× |

**What the September 2026 work did to this table.** Against the 2026-09-11
run, every v2 decode row moved up, which is the decode rounds arriving
everywhere rather than on `twitter` alone: `twitter` 2.13× → 2.97×, `citm`
3.01× → 4.19×, `text-ascii` 1.79× → 2.59×, `dense` 3.28× → 4.05×, `skip`
1.53× → 1.95×, and the three `page-*` sizes 2.2× → 2.6–2.8× together; the
canada round then took the three float rows further than any of those,
`canada` 1.32× → 4.32×, `floats` 2.02× → 4.23× and `numbers` 1.21× → 1.91×
(and 1.09× → 2.12×, 1.35× → 1.90× and 0.91× → 1.16× on `encoding/json`,
whose decode shares the parser). The encode columns moved on the string
heavy rows, which is the word-at-a-time `ModeHTML` scan and then the encode
round's fused scan-and-copy: `text-ascii` 2.23× → 2.65×, `unique-strings`
2.08× → 2.73×, `text-emoji` 1.17× → 1.42× and, against the previous table
(`4777ed8`) rather than the 2026-09-11 run, `text-escaped` 1.74× → 2.16×,
`twitter` itself 3.95× → 4.67×, `dense` 4.37× → 5.36× and `sparse`
8.26× → 11.19× — and down on the rows whose strings are dense non-ASCII
from end to end, which the next paragraph is about. The v1 decode column is flat
to +0.14× outside the float rows,
as it should be — nothing on the September branches touched the public API
path it stays on except the parser. Of the two rows that were below 1×,
`text-escaped` (0.87×) and `numbers` (0.91×) on v1 decode, the canada
round's parser took `numbers` to 1.16×, so `text-escaped` is the one row
left.

**What the encode round cost, which this run is the first to show.** Against
the previous table, measured on `4777ed8` — the tree before the encode round
— the five `text-*` encode rows whose strings are non-ASCII went down on
both libraries while every other encode row went up: on `json/v2`,
`text-cyrillic` 2.37× → 1.74×, `text-cjk` 1.76× → 1.50×, `text-hangul`
1.47× → 1.23×, `text-latin` 1.59× → 1.48×, `text-emoji` 1.54× → 1.42×. That
is not drift. An A/B of that tree's `bench/shapes` binary against this one,
two rounds interleaved at `-count 6` (n=12), puts the generated side at
**+32%** on Cyrillic, **+19%** on Hangul, **+16%** on CJK, **+9%** on emoji
and **+6%** on Latin, with the reflection side level throughout and, in the
same A/B, `twitter` at **−16%**, `twitter-compact` −18%, `text-escaped`
−15%, `text-ascii` −4% and `unique-strings` level; the decodes of the same
shapes read level to +6%. Binaries built at the merges of PR #37 (the encode
round) and PR #39 (the codegen fold) read the same as this tree on those
five rows, to within 3%, so the whole of the move is the encode round's, and
since the ASCII-only rows did not lose, it is the non-ASCII copy rather than
the ASCII scan's stores: `copyNonASCII` stores each word it validates, which
is a win on `twitter`'s runs — 56 bytes on average, among ASCII — and a
loss against the scan-then-`memmove` it replaced on a string that is
nothing but Cyrillic or Hangul from its first byte to its last. The text
round (see "The text round" under "Measured and rejected") took that lever
the same day: the five `json/v2` encode cells above are that round's, from
its own three-way A/B (`4777ed8`, `main` at `088a337`, the round's tree,
two rounds of `-count 6` each) rather than from the suite run the rest of
the table comes from, and against `4777ed8` — the tree before the encode
round — they now read `text-latin` −25%, `text-cyrillic` −28%,
`text-hangul` −8%, `text-cjk` level (+0.5%, p = 0.03) and `text-emoji` +5%
(the rest p < 0.001; n = 12), with the reflection side within ±1% throughout, `twitter` on the
pooled `bench/gen` A/B level on both libraries, and the `encoding/json`
encode column untouched, since that path's appender was not changed. The
emoji row is the one residue of the encode round's trade: an emoji among
ASCII costs its word store in the fused scan, which is the design that won
`twitter` its 16%.

What held from the start: the ratios do not depend on document size
(`page-3k` to `page-100k` are flat), on whitespace (`twitter-compact`,
`page-12k-indented`), on strings repeating (`unique-strings`), on member
density in either direction (`dense`, `sparse`), on unknown members (`skip`),
or on the real corpus whose bytes are structure and integers (`citm`). The
README's numbers were never a property of `twitter.json`.

What did not hold, and what was done about it:

- **A generated type below the top level lost the encode win on json/v2.**
  `[]Item` and `map[string]Item` encoded at 0.84× and 0.83× against
  reflection while the same items behind a top-level object were 2.18×,
  because the direct path covered one top-level value and every element of
  a slice or map went through `MarshalJSONTo` on the public API, whose
  `WriteValue` re-validates and reformats what `odjsonAppend` produced — the
  public API ceiling measured above, seen from the other side. The direct
  path now takes a value at any depth (see "The direct path"): `[]Item` reads
  2.47× / 2.41×, `map[string]Item` 2.19× / 2.01×, and `[]Page` 2.79× / 2.59×.
  The map rows sit below the slice rows because json/v2's reflection writes
  a map's members through its own fast path and the map keys are still its
  work either way.
- **`encoding/json` encode was a loss on any string heavy document.** Every
  `text-*` row was 0.43–0.55× and `twitter` 0.96×: `encoding/json`'s
  `Marshal` calls the same `MarshalJSONTo`, but with its own flag word, which
  the direct path declined, so every v1 encode paid the reformat. The path
  now recognises that word and writes `ModeV2HTML`, which is what the
  reformat made of the public path's bytes. `twitter` reads 3.57×, `small`
  3.90×, the `text-*` rows 1.06–1.85×, and every v1 encode row is now above
  1×. v1 *decode* stayed on the public path at the time — its flags allow invalid
  UTF-8 and duplicate names, which the strict parsers refuse — so those rows
  are unchanged, `text-escaped` (0.87×) and `numbers` (0.91×) among them
  (`numbers` has since moved to 1.16×, by the canada round's parser, which
  that path shares).
- **Non-ASCII text outside the CJK three byte range was slower than
  reflection.** The fused UTF-8 scan in `odjsonrt/utf8.go` settled only
  three byte sequences with leads E1–EC and EE–EF on its own and handed
  everything else to `utf8.DecodeRune` one rune per call: Latin-1 and
  Cyrillic encoded at 0.77× and 0.81×, emoji at 0.94×. It now settles every
  sequence length, four two byte or two four byte sequences per word, a
  word of accented Latin text is taken whole (`swarLatin`), and a lone two
  or four byte sequence among ASCII is settled in place. Cyrillic reads
  1.74× / 2.68×, Latin 1.48× / 1.91×, emoji 1.42× / 1.35×; Latin stays below
  ASCII (2.65×) because an accent every few bytes still ends each word scan
  early.
- **Full precision floats were level, and are not any more.** On 2026-09-11
  `canada` and the synthetic `floats` encoded at 1.01–1.07× on both
  libraries and `numbers` at 1.14×: the short decimal path declined them
  and both sides then ran `strconv`'s shortest formatting, which was the
  whole cost. The three encode rows in the table — `floats` 1.50×, `numbers`
  1.37×, `canada` 1.16× — postdate `odjsonrt/ftoa.go` dropping `strconv`
  (see "Float formatting"), which was measured on 2026-09-12 like this:
  against the tree of the day before, the generated side reads `floats`
  −28%, `numbers` −15% (four `-randlayout` builds a side, five interleaved
  runs, n=20, p=0.000) and `canada` −12% (`-count 5`, one layout each
  side; the round-one binaries had read −17%, and the base side alone moved
  5% between the two builds, which is the layout noise the pooling is
  for), with
  `small` and `twitter` within the noise of their untouched decode rows
  (encode `small` +1.5% / +2.7% at p=0.42 / 0.06 under `json/v2` /
  `encoding/json`, against a v1 `twitter` decode that moved +1.9% at
  p=0.010 without being touched). The short path itself had moved
  the day before, when it started proving a candidate by one division
  instead of a two-word argument and accepting every short decimal rather
  than 93% of them, which is where `small`'s encode went from 290 to 272 ns.

sonic and go-json behave as the floor predicts on every shape. In the
2026-09-30 run (the shapes sitting described under "The other libraries on
the shapes", `lib=sonic|go-json`, gen over plain), the generated codec is
slower on all 26 encode rows on sonic (0.14–0.79×) and on 25 of 26 on
go-json (0.21–0.88×, `sparse` the single exception at 1.05×), and on most
decode rows. On sonic the decode exceptions are the ones the README
already names, `small` (1.14×), and shapes of the same kind, `dense`
(1.46×) and `sparse` (1.32×), where the document is mostly member names
and the skip-and-validate pass it makes before calling `UnmarshalJSON` is
cheap relative to its own decode; since the fifth decode round the
`page-*` sizes, `array-pages` and `numbers` join them (1.08–1.13×), and it
sits level on `page-12k-indented`, `map-items-in`, `citm` and `skip`.
go-json v0.11.1 gains on `canada` alone (1.24×), where its own float
parsing is the slow part, and is level on `page-12k`, `page-100k` and
`floats`. Both remain far behind what the same decoder does under
`json/v2`, which is the point of the floor section: on `twitter` their
decode rows read 0.82× and 0.67× against 2.90× in the same run (2.97× in
the 2026-09-13 table above).

A parallel audit the same day measured the same top-level-only scope from the
other direction (`Marshal([]T)` of twitter 1.23× slower, `MarshalWrite` 1.62×
slower, decode never regressing), so the two runs agreed on the diagnosis;
`MarshalWrite` and every other `io.Writer` / `io.Reader` entry point remain on
the public path by design.

### The other libraries on the shapes

The tables at the top of this page compare odjson with the other libraries
on three payloads. Since 2026-09-14 `bench/shapes` runs those libraries too,
so the comparison can be read on every shape: the four hosts as they ship
(their `plain` rows, which the ratios above are computed against),
`sonic.ConfigStd`, json-iterator, segmentio, jettison (encode only), sonnet,
simdjson-go (decode only), easyjson on a declaration of its own that carries
its generated code (`bench/shapes/easyjson`), and gojay. Two of them cover
the reference rows only — `twitter`, `small`, `twitter-compact` — because
their code is written by hand per type (`bench/gojay`'s codec,
`bench/plain/simdjson.go`'s walk) and the other 24 shapes would each need a
codec of their own; easyjson has no row on the two top-level collections,
since it generates for struct types. Every other pair runs, and `TestShapes`
holds each library to `encoding/json`'s reading of the plain value on each
shape, which all of them pass, `numbers` included.

The run: 2026-09-30, the whole suite in one process at `-count 6` with
`ODJSON_BENCH_CORPUS` set, on `perf/decode-round5` at `ea59374` with
go-json v0.11.1 — the same sitting as the tables at the top of this page;
the 2026-09-13 gen-against-plain table above is `7d57f14`, before the text
round (PR #44). Same machine (Ryzen 9 7950X, Linux, Go 1.27.1). The ratio
is the library's own time over odjson's under `json/v2`
(`lib=json-v2/side=gen`), both medians of the six, so 2× means odjson takes
half the time and anything under 1× means the library is faster. Seven rows,
the doc shapes' and the characteristic shapes' together, had a spread (max
− min over the median) above 10%, and each was re-run with odjson's row in
the same process at `-count 20`: every one came back within 5% spread and
within 2% of the suite's ratio, and the re-run figures are the ones in the
tables. `map-items-in` is new in this sitting: the `map-items` map behind a
struct member, where the generated decoder reads the map itself. A ratio
between 0.95× and 1.05× is read as level.

**Marshal**, library over odjson (json/v2):

| shape | `encoding/json` | `json/v2` | sonic | sonic-std | go-json | json-iterator | segmentio | jettison | sonnet | simdjson-go | easyjson | gojay |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `twitter` | 4.76× | 4.60× | 1.17× | 1.40× | 2.19× | 4.82× | 2.56× | 3.45× | 2.50× | — | 4.85× | 3.77× |
| `small` | 4.10× | 4.18× | 1.05× | 1.38× | 1.41× | 2.35× | 1.50× | 1.82× | 2.80× | — | 2.16× | 2.29× |
| `twitter-compact` | 4.80× | 4.64× | 1.17× | 1.43× | 2.21× | 4.91× | 2.58× | 3.51× | 2.52× | — | 4.89× | 3.83× |
| `page-3k` | 2.93× | 2.62× | 0.99× | 1.30× | 1.06× | 2.48× | 1.13× | 1.68× | 1.62× | — | 1.13× | — |
| `page-12k` | 3.09× | 2.78× | 1.04× | 1.34× | 1.11× | 2.62× | 1.21× | 1.77× | 1.66× | — | 1.13× | — |
| `page-100k` | 3.18× | 2.86× | 1.10× | 1.41× | 1.16× | 2.68× | 1.28× | 1.82× | 1.70× | — | 1.17× | — |
| `page-12k-indented` | 3.08× | 2.78× | 1.03× | 1.33× | 1.10× | 2.58× | 1.19× | 1.71× | 1.65× | — | 1.13× | — |
| `array-items` | 2.69× | 2.41× | 0.93× | 1.19× | 0.97× | 2.27× | 1.06× | 1.52× | 1.46× | — | — | — |
| `array-pages` | 3.09× | 2.83× | 1.03× | 1.33× | 1.12× | 2.62× | 1.21× | 1.73× | 1.67× | — | — | — |
| `map-items` | 2.51× | 2.05× | 0.76× | 1.01× | 0.91× | 2.15× | 1.23× | 1.41× | 1.32× | — | — | — |
| `map-items-in` | 3.30× | 2.68× | 0.98× | 1.30× | 1.17× | 2.83× | 1.58× | 1.88× | 1.70× | — | 1.10× | — |
| `generic` | 2.75× | 2.01× | 1.69× | 2.00× | 2.08× | 6.46× | 2.49× | 3.64× | 1.96× | — | 2.94× | — |
| `text-ascii` | 3.03× | 3.01× | 0.73× | 0.85× | 0.86× | 2.75× | 1.36× | 3.91× | 1.72× | — | 2.32× | — |
| `text-latin` | 2.17× | 2.17× | 0.39× | 0.52× | 2.12× | 2.26× | 2.25× | 2.15× | 2.63× | — | 1.98× | — |
| `text-cyrillic` | 3.25× | 3.23× | 0.40× | 0.54× | 3.41× | 3.55× | 3.79× | 3.42× | 2.74× | — | 3.18× | — |
| `text-cjk` | 1.80× | 1.75× | 0.29× | 0.38× | 1.87× | 1.95× | 1.93× | 1.82× | 1.56× | — | 1.69× | — |
| `text-hangul` | 1.62× | 1.56× | 0.26× | 0.35× | 1.83× | 1.78× | 1.80× | 1.68× | 1.41× | — | 1.58× | — |
| `text-emoji` | 1.61× | 1.63× | 0.34× | 0.48× | 1.58× | 1.59× | 1.67× | 1.65× | 1.87× | — | 1.40× | — |
| `text-escaped` | 3.34× | 2.20× | 0.84× | 1.98× | 1.51× | 3.47× | 3.77× | 3.52× | 4.00× | — | 3.63× | — |
| `unique-strings` | 2.95× | 2.95× | 0.79× | 0.89× | 1.14× | 2.44× | 1.45× | 3.49× | 1.74× | — | 2.18× | — |
| `numbers` | 1.49× | 1.51× | 0.65× | 0.67× | 1.35× | 1.28× | 1.22× | 1.22× | 1.36× | — | 1.36× | — |
| `floats` | 1.55× | 1.55× | 1.12× | 1.20× | 1.34× | 1.30× | 1.25× | 1.29× | 1.39× | — | 1.31× | — |
| `dense` | 5.36× | 5.43× | 1.18× | 1.25× | 1.98× | 3.72× | 2.29× | 2.97× | 2.89× | — | 2.64× | — |
| `sparse` | 9.96× | 11.14× | 1.53× | 1.61× | 2.67× | 5.64× | 3.46× | 5.00× | 6.28× | — | 2.37× | — |
| `canada` | 1.27× | 1.27× | 0.96× | 1.04× | 1.09× | 1.05× | 1.02× | 1.07× | 1.14× | — | 1.07× | — |
| `citm` | 4.58× | 4.55× | 1.26× | 1.42× | 1.63× | 2.98× | 1.90× | 2.30× | 2.24× | — | 1.92× | — |

**Unmarshal**, library over odjson (json/v2):

| shape | `encoding/json` | `json/v2` | sonic | sonic-std | go-json | json-iterator | segmentio | jettison | sonnet | simdjson-go | easyjson | gojay |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `twitter` | 4.02× | 2.90× | 1.38× | 1.66× | 1.07× | 2.97× | 2.37× | — | 2.00× | 1.68× | 2.74× | 6.91× |
| `small` | 4.12× | 3.42× | 1.80× | 1.97× | 0.93× | 2.07× | 2.04× | — | 2.08× | 2.88× | 1.99× | 1.68× |
| `twitter-compact` | 4.02× | 2.99× | 1.25× | 1.54× | 0.95× | 2.94× | 2.29× | — | 1.76× | 1.80× | 2.37× | 5.62× |
| `page-3k` | 3.20× | 2.80× | 1.43× | 1.76× | 1.08× | 2.10× | 2.57× | — | 1.77× | — | 1.73× | — |
| `page-12k` | 3.52× | 3.08× | 1.44× | 1.81× | 1.18× | 2.23× | 2.79× | — | 1.89× | — | 1.83× | — |
| `page-100k` | 3.57× | 3.13× | 1.42× | 1.79× | 1.20× | 2.26× | 2.84× | — | 1.91× | — | 1.83× | — |
| `page-12k-indented` | 3.31× | 2.85× | 1.41× | 1.76× | 1.17× | 2.19× | 2.75× | — | 1.91× | — | 1.85× | — |
| `array-items` | 3.03× | 2.65× | 1.18× | 1.51× | 1.02× | 1.93× | 2.43× | — | 1.62× | — | — | — |
| `array-pages` | 3.44× | 2.98× | 1.45× | 1.81× | 1.12× | 2.19× | 2.63× | — | 1.81× | — | — | — |
| `map-items` | 2.48× | 2.17× | 1.00× | 1.28× | 0.88× | 1.63× | 1.99× | — | 1.41× | — | — | — |
| `map-items-in` | 3.12× | 2.72× | 1.30× | 1.65× | 1.11× | 2.07× | 2.51× | — | 1.77× | — | 1.58× | — |
| `generic` | 4.41× | 2.06× | 1.16× | 1.52× | 0.90× | 1.98× | 2.41× | — | 1.37× | — | 1.71× | — |
| `text-ascii` | 3.16× | 2.04× | 0.80× | 1.38× | 1.11× | 2.18× | 1.23× | — | 1.79× | — | 1.19× | — |
| `text-latin` | 2.58× | 1.55× | 0.43× | 0.78× | 1.51× | 1.18× | 4.92× | — | 2.68× | — | 0.65× | — |
| `text-cyrillic` | 4.47× | 2.46× | 0.42× | 0.77× | 1.32× | 1.17× | 4.63× | — | 2.46× | — | 0.63× | — |
| `text-cjk` | 3.55× | 1.94× | 0.42× | 0.78× | 1.24× | 1.18× | 4.18× | — | 1.86× | — | 0.63× | — |
| `text-hangul` | 3.03× | 1.64× | 0.36× | 0.66× | 1.04× | 1.00× | 3.55× | — | 1.58× | — | 0.54× | — |
| `text-emoji` | 2.10× | 1.29× | 0.41× | 0.74× | 1.07× | 1.10× | 3.94× | — | 2.01× | — | 0.61× | — |
| `text-escaped` | 4.33× | 3.25× | 1.06× | 1.07× | 1.40× | 3.53× | 4.93× | — | 2.44× | — | 2.27× | — |
| `unique-strings` | 3.32× | 2.44× | 0.85× | 1.43× | 1.08× | 1.93× | 1.40× | — | 1.65× | — | 1.54× | — |
| `numbers` | 5.26× | 4.01× | 1.97× | 1.98× | 1.52× | 4.08× | 2.78× | — | 2.11× | — | 3.69× | — |
| `floats` | 5.39× | 4.49× | 1.45× | 1.46× | 1.67× | 5.11× | 3.86× | — | 2.78× | — | 3.23× | — |
| `dense` | 4.74× | 3.90× | 2.86× | 2.93× | 1.01× | 3.28× | 1.94× | — | 2.16× | — | 2.78× | — |
| `sparse` | 3.18× | 2.77× | 1.71× | 1.88× | 0.79× | 1.95× | 1.49× | — | 1.63× | — | 1.80× | — |
| `canada` | 5.52× | 4.75× | 1.32× | 1.35× | 2.02× | 5.62× | 3.92× | — | 3.02× | — | 3.22× | — |
| `citm` | 4.92× | 3.79× | 2.06× | 2.22× | 1.80× | 3.42× | 2.30× | — | 2.65× | — | 4.07× | — |
| `skip` | 2.96× | 2.70× | 1.23× | 1.42× | 0.77× | 2.01× | 1.84× | — | 1.33× | — | 1.53× | — |

The same run as absolute times, each library on its own declaration — the
reflection libraries and `sonic.ConfigStd` on `plain`, easyjson and gojay on
the declaration that carries their code, and odjson's column
`lib=json-v2/side=gen` — so a library can be read on its own, without odjson
in the cell. Medians of the six (of the twenty for the re-run rows), in the
unit each row is easiest to read in; the ratio tables above are these
columns divided by the first. A dash is a row that does not run: simdjson-go
and gojay off the reference rows, easyjson on the two top-level collections,
jettison and simdjson-go in the direction they do not do; `skip` has no
encode row at all, since the document encodes to the same bytes as one
without the unknown members.

**Marshal**, time per operation:

| shape | odjson | `encoding/json` | `json/v2` | sonic | sonic-std | go-json | json-iterator | segmentio | jettison | sonnet | simdjson-go | easyjson | gojay |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `twitter` | 83.1 µs | 396 µs | 382 µs | 97.1 µs | 116 µs | 182 µs | 401 µs | 213 µs | 286 µs | 207 µs | — | 403 µs | 313 µs |
| `small` | 241 ns | 991 ns | 1.01 µs | 252 ns | 334 ns | 339 ns | 568 ns | 363 ns | 440 ns | 677 ns | — | 522 ns | 552 ns |
| `twitter-compact` | 82.7 µs | 397 µs | 383 µs | 97.0 µs | 119 µs | 183 µs | 406 µs | 213 µs | 290 µs | 209 µs | — | 404 µs | 316 µs |
| `page-3k` | 4.14 µs | 12.1 µs | 10.8 µs | 4.11 µs | 5.37 µs | 4.37 µs | 10.3 µs | 4.68 µs | 6.95 µs | 6.71 µs | — | 4.67 µs | — |
| `page-12k` | 16.1 µs | 49.9 µs | 44.9 µs | 16.7 µs | 21.5 µs | 17.9 µs | 42.3 µs | 19.5 µs | 28.5 µs | 26.8 µs | — | 18.3 µs | — |
| `page-100k` | 124 µs | 396 µs | 356 µs | 137 µs | 176 µs | 144 µs | 334 µs | 159 µs | 227 µs | 212 µs | — | 146 µs | — |
| `page-12k-indented` | 16.2 µs | 49.9 µs | 45.1 µs | 16.7 µs | 21.6 µs | 17.9 µs | 41.8 µs | 19.3 µs | 27.7 µs | 26.8 µs | — | 18.3 µs | — |
| `array-items` | 18.1 µs | 48.7 µs | 43.7 µs | 16.8 µs | 21.6 µs | 17.5 µs | 41.2 µs | 19.2 µs | 27.6 µs | 26.4 µs | — | — | — |
| `array-pages` | 19.4 µs | 59.9 µs | 54.8 µs | 20.0 µs | 25.8 µs | 21.6 µs | 50.8 µs | 23.4 µs | 33.5 µs | 32.4 µs | — | — | — |
| `map-items` | 23.1 µs | 58.0 µs | 47.5 µs | 17.6 µs | 23.4 µs | 21.1 µs | 49.8 µs | 28.5 µs | 32.7 µs | 30.4 µs | — | — | — |
| `map-items-in` | 18.2 µs | 59.9 µs | 48.7 µs | 17.7 µs | 23.6 µs | 21.2 µs | 51.5 µs | 28.6 µs | 34.1 µs | 30.8 µs | — | 19.9 µs | — |
| `generic` | 20.1 µs | 56.0 µs | 40.5 µs | 34.0 µs | 40.2 µs | 42.0 µs | 130 µs | 50.1 µs | 73.4 µs | 39.4 µs | — | 59.2 µs | — |
| `text-ascii` | 2.27 µs | 6.90 µs | 6.85 µs | 1.66 µs | 1.94 µs | 1.97 µs | 6.25 µs | 3.10 µs | 8.90 µs | 3.91 µs | — | 5.28 µs | — |
| `text-latin` | 4.33 µs | 9.37 µs | 9.36 µs | 1.67 µs | 2.26 µs | 9.15 µs | 9.77 µs | 9.74 µs | 9.29 µs | 11.4 µs | — | 8.55 µs | — |
| `text-cyrillic` | 4.34 µs | 14.1 µs | 14.0 µs | 1.72 µs | 2.33 µs | 14.8 µs | 15.4 µs | 16.4 µs | 14.9 µs | 11.9 µs | — | 13.8 µs | — |
| `text-cjk` | 6.11 µs | 11.0 µs | 10.7 µs | 1.74 µs | 2.33 µs | 11.4 µs | 11.9 µs | 11.8 µs | 11.1 µs | 9.53 µs | — | 10.3 µs | — |
| `text-hangul` | 6.59 µs | 10.7 µs | 10.3 µs | 1.71 µs | 2.32 µs | 12.1 µs | 11.7 µs | 11.9 µs | 11.1 µs | 9.30 µs | — | 10.4 µs | — |
| `text-emoji` | 4.92 µs | 7.95 µs | 8.03 µs | 1.66 µs | 2.38 µs | 7.78 µs | 7.82 µs | 8.21 µs | 8.13 µs | 9.21 µs | — | 6.87 µs | — |
| `text-escaped` | 4.21 µs | 14.1 µs | 9.25 µs | 3.52 µs | 8.34 µs | 6.37 µs | 14.6 µs | 15.8 µs | 14.8 µs | 16.8 µs | — | 15.3 µs | — |
| `unique-strings` | 5.89 µs | 17.4 µs | 17.4 µs | 4.65 µs | 5.26 µs | 6.71 µs | 14.4 µs | 8.53 µs | 20.6 µs | 10.3 µs | — | 12.9 µs | — |
| `numbers` | 46.4 µs | 69.2 µs | 70.1 µs | 30.1 µs | 31.3 µs | 62.5 µs | 59.3 µs | 56.4 µs | 56.7 µs | 63.2 µs | — | 63.2 µs | — |
| `floats` | 1.59 ms | 2.47 ms | 2.47 ms | 1.78 ms | 1.91 ms | 2.13 ms | 2.06 ms | 1.99 ms | 2.05 ms | 2.21 ms | — | 2.08 ms | — |
| `dense` | 11.4 µs | 61.3 µs | 62.0 µs | 13.5 µs | 14.2 µs | 22.7 µs | 42.5 µs | 26.2 µs | 33.9 µs | 33.0 µs | — | 30.1 µs | — |
| `sparse` | 3.20 µs | 31.9 µs | 35.7 µs | 4.90 µs | 5.17 µs | 8.56 µs | 18.1 µs | 11.1 µs | 16.0 µs | 20.1 µs | — | 7.58 µs | — |
| `canada` | 4.05 ms | 5.16 ms | 5.16 ms | 3.88 ms | 4.20 ms | 4.44 ms | 4.27 ms | 4.13 ms | 4.32 ms | 4.61 ms | — | 4.34 ms | — |
| `citm` | 193 µs | 886 µs | 880 µs | 244 µs | 274 µs | 314 µs | 576 µs | 367 µs | 445 µs | 432 µs | — | 372 µs | — |

**Unmarshal**, time per operation:

| shape | odjson | `encoding/json` | `json/v2` | sonic | sonic-std | go-json | json-iterator | segmentio | jettison | sonnet | simdjson-go | easyjson | gojay |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `twitter` | 358 µs | 1.44 ms | 1.04 ms | 492 µs | 594 µs | 382 µs | 1.06 ms | 849 µs | — | 715 µs | 602 µs | 980 µs | 2.47 ms |
| `small` | 552 ns | 2.27 µs | 1.89 µs | 992 ns | 1.09 µs | 514 ns | 1.14 µs | 1.12 µs | — | 1.15 µs | 1.59 µs | 1.10 µs | 926 ns |
| `twitter-compact` | 333 µs | 1.34 ms | 994 µs | 414 µs | 511 µs | 317 µs | 976 µs | 762 µs | — | 586 µs | 598 µs | 787 µs | 1.87 ms |
| `page-3k` | 6.51 µs | 20.8 µs | 18.2 µs | 9.29 µs | 11.5 µs | 7.05 µs | 13.6 µs | 16.7 µs | — | 11.6 µs | — | 11.2 µs | — |
| `page-12k` | 25.1 µs | 88.5 µs | 77.3 µs | 36.1 µs | 45.4 µs | 29.6 µs | 56.1 µs | 70.2 µs | — | 47.5 µs | — | 45.9 µs | — |
| `page-100k` | 198 µs | 705 µs | 618 µs | 280 µs | 353 µs | 237 µs | 446 µs | 561 µs | — | 377 µs | — | 361 µs | — |
| `page-12k-indented` | 28.7 µs | 94.9 µs | 81.7 µs | 40.6 µs | 50.5 µs | 33.6 µs | 62.8 µs | 78.9 µs | — | 54.7 µs | — | 53.1 µs | — |
| `array-items` | 28.5 µs | 86.2 µs | 75.4 µs | 33.5 µs | 43.0 µs | 29.0 µs | 55.0 µs | 69.1 µs | — | 46.2 µs | — | — | — |
| `array-pages` | 32.0 µs | 110 µs | 95.6 µs | 46.5 µs | 57.8 µs | 35.8 µs | 70.1 µs | 84.1 µs | — | 58.0 µs | — | — | — |
| `map-items` | 38.3 µs | 95.1 µs | 83.2 µs | 38.1 µs | 49.0 µs | 33.5 µs | 62.3 µs | 76.2 µs | — | 54.0 µs | — | — | — |
| `map-items-in` | 30.8 µs | 96.2 µs | 83.9 µs | 40.1 µs | 50.7 µs | 34.1 µs | 63.8 µs | 77.5 µs | — | 54.7 µs | — | 48.8 µs | — |
| `generic` | 45.5 µs | 201 µs | 93.5 µs | 53.0 µs | 68.9 µs | 40.8 µs | 90.0 µs | 110 µs | — | 62.5 µs | — | 77.5 µs | — |
| `text-ascii` | 3.61 µs | 11.4 µs | 7.34 µs | 2.88 µs | 4.97 µs | 3.99 µs | 7.87 µs | 4.42 µs | — | 6.44 µs | — | 4.28 µs | — |
| `text-latin` | 6.67 µs | 17.2 µs | 10.4 µs | 2.89 µs | 5.20 µs | 10.0 µs | 7.84 µs | 32.8 µs | — | 17.9 µs | — | 4.32 µs | — |
| `text-cyrillic` | 6.93 µs | 31.0 µs | 17.0 µs | 2.88 µs | 5.34 µs | 9.14 µs | 8.11 µs | 32.0 µs | — | 17.1 µs | — | 4.37 µs | — |
| `text-cjk` | 6.83 µs | 24.3 µs | 13.2 µs | 2.89 µs | 5.34 µs | 8.45 µs | 8.07 µs | 28.5 µs | — | 12.7 µs | — | 4.29 µs | — |
| `text-hangul` | 7.94 µs | 24.0 µs | 13.0 µs | 2.88 µs | 5.22 µs | 8.27 µs | 7.94 µs | 28.2 µs | — | 12.6 µs | — | 4.28 µs | — |
| `text-emoji` | 7.05 µs | 14.8 µs | 9.10 µs | 2.87 µs | 5.18 µs | 7.51 µs | 7.78 µs | 27.8 µs | — | 14.1 µs | — | 4.31 µs | — |
| `text-escaped` | 11.5 µs | 49.6 µs | 37.3 µs | 12.1 µs | 12.3 µs | 16.0 µs | 40.4 µs | 56.5 µs | — | 27.9 µs | — | 26.0 µs | — |
| `unique-strings` | 10.8 µs | 36.0 µs | 26.5 µs | 9.20 µs | 15.5 µs | 11.7 µs | 20.9 µs | 15.2 µs | — | 17.8 µs | — | 16.7 µs | — |
| `numbers` | 32.0 µs | 168 µs | 128 µs | 63.1 µs | 63.2 µs | 48.6 µs | 130 µs | 89.0 µs | — | 67.5 µs | — | 118 µs | — |
| `floats` | 1.21 ms | 6.55 ms | 5.45 ms | 1.76 ms | 1.77 ms | 2.02 ms | 6.20 ms | 4.68 ms | — | 3.38 ms | — | 3.92 ms | — |
| `dense` | 27.5 µs | 130 µs | 107 µs | 78.7 µs | 80.4 µs | 27.9 µs | 90.0 µs | 53.2 µs | — | 59.2 µs | — | 76.3 µs | — |
| `sparse` | 18.8 µs | 59.6 µs | 51.9 µs | 32.1 µs | 35.2 µs | 14.8 µs | 36.7 µs | 28.0 µs | — | 30.7 µs | — | 33.9 µs | — |
| `canada` | 2.48 ms | 13.67 ms | 11.78 ms | 3.28 ms | 3.34 ms | 5.00 ms | 13.93 ms | 9.71 ms | — | 7.48 ms | — | 7.97 ms | — |
| `citm` | 598 µs | 2.95 ms | 2.27 ms | 1.23 ms | 1.33 ms | 1.08 ms | 2.03 ms | 1.38 ms | — | 1.58 ms | — | 2.44 ms | — |
| `skip` | 55.2 µs | 163 µs | 149 µs | 67.8 µs | 78.4 µs | 42.4 µs | 111 µs | 101 µs | — | 73.4 µs | — | 84.3 µs | — |

What the tables say, beyond the three payloads:

- **Every reflection library is behind on every encode row but `canada`.**
  json-iterator (1.05–6.46×), segmentio (1.06–3.79×, level on `canada`),
  jettison (1.07–5.00×), sonnet (1.14–6.28×), and `encoding/json` and
  `json/v2` themselves (1.27–11.14×) are behind odjson on all 26; so are
  the two generators, easyjson (1.07–4.89×) and gojay (2.29–3.83× on its
  three rows). The narrow cells are the float corpora, where every library
  is formatting the same coordinate pairs (111k in `canada`, 23k in
  `floats`) and the codec around them is a small part of the row: `canada`
  reads 1.02–1.27× against every library but sonic, which is level
  (0.96×), and `floats` 1.12–1.55×. The next narrowest are segmentio's
  `array-items` (1.06×) and `page-3k` (1.13×) and easyjson's `page-*` cells
  (1.13–1.17×): `Item` carries a `time.Time` and a `map[string]string`,
  which the generated codec hands to the runtime, and those rows are where
  odjson's own margin over `json/v2` is the narrowest of the object shapes
  (2.41–2.86×).
- **go-json v0.11.1's encoder is behind on the object shapes.** It is
  behind on 23 of the 26 encode rows (1.06× on `page-3k` to 3.41× on
  `text-cyrillic`: its non-ASCII text encode is no faster than
  reflection's), level on `array-items` (0.97×) and ahead on `text-ascii`
  (0.86×) and on the top-level `map-items` (0.91×), which is `json/v2`'s own
  map encoding around the generated `Item`; behind the same map inside a
  struct, `map-items-in`, it is 1.17×.
- **sonic's encode is what the floor section says it is.** Default sonic is
  ahead on 11 of the 26 encode rows — the six `text-*` rows without
  escapes at 0.26–0.73×, `text-escaped` 0.84×, `map-items` 0.76×,
  `numbers` 0.65×, `unique-strings` 0.79× and `array-items` 0.93× — level
  on seven (`small`, `page-3k`, `page-12k`, `page-12k-indented`,
  `array-pages`, `map-items-in`, `canada`) and behind on eight
  (`page-100k` 1.10×, `floats` 1.12×, `twitter` and `twitter-compact`
  1.17×, `dense` 1.18×, `citm` 1.26×, `sparse` 1.53×, `generic` 1.69×).
  `ConfigStd`, which escapes HTML and validates UTF-8 as odjson does, is
  ahead on eight (the `text-*` rows but `escaped`, `unique-strings`,
  `numbers`), level on two and behind on sixteen. The text rows are the
  cost of the encode round's fused non-ASCII copy measured against a SIMD
  encoder rather than against reflection: on `text-cjk` odjson writes 6.1 µs
  to sonic's 1.7 µs, while on `text-ascii` it is 2.3 µs to 1.7 µs.
- **On decode, the reflection libraries are behind everywhere.**
  json-iterator is behind on 26 of 27 rows (1.10× on `text-emoji` to
  5.62× on `canada`) and level on `text-hangul` (1.00×), segmentio on all
  27 (1.23× on `text-ascii` to 4.93× on `text-escaped`: its decoder is
  slowest on non-ASCII text, 28–33 µs against odjson's 6.7–7.9), sonnet on
  all 27 (1.33× on `skip` to 3.02× on `canada`). simdjson-go's three rows
  read 1.68×, 2.88× and 1.80× and gojay's 6.91×, 1.68× and 5.62×.
- **easyjson decodes dense non-ASCII text faster than odjson, because it
  does not validate it.** easyjson is behind on 19 of its 24 decode rows
  (1.19× on `text-ascii` to 4.07× on `citm`) and ahead on the five `text-*`
  rows whose strings are non-ASCII: `text-latin` 0.65×, `text-cyrillic`
  0.63×, `text-cjk` 0.63×, `text-hangul` 0.54×, `text-emoji` 0.61×. Its time
  on those rows is the 4.3 µs it takes on `text-ascii`, where odjson reads
  3.6 µs; odjson's grows with the non-ASCII share, to 6.7–7.9 µs. easyjson's
  lexer takes a string without escapes as its raw bytes — checked on the
  2026-09-14 tree: `ej.Unmarshal` accepts `"ab\xffcd"` and a lone `\ud800`
  without error, where `json/v2` and the generated `UnmarshalJSONFrom`
  refuse both — so the row is not doing the same job. Default sonic, which
  does not validate either, reads 2.9 µs on every text row; `ConfigStd`,
  which does, reads 5.2–5.3 µs on the five and is still ahead of odjson on
  each (0.66–0.78×). That is the measurement to start the next decode
  round from: a validating decoder holds 5.2 µs flat across scripts where
  odjson's cost climbs from 3.6 to 7.9 µs.
- **sonic's decode rows are the floor section's, seen per shape.** It is
  ahead on the five non-ASCII `text-*` rows (0.36–0.43×), `text-ascii`
  (0.80×) and `unique-strings` (0.85×), level on `map-items`, and behind on
  the other 19, by 1.06× (`text-escaped`) to 2.86× (`dense`).
- **go-json v0.11.1 is the one library here that decodes level with odjson
  across the board.** It is ahead on five rows — `skip` 0.77×, `sparse`
  0.79×, `map-items` 0.88× (top-level, `json/v2`'s map around the generated
  `Item`), `generic` 0.90×, `small` 0.93× — level on four
  (`twitter-compact`, `array-items`, `text-hangul`, `dense`) and behind on
  the other 18, by 1.07× (`twitter`, `text-emoji`) to 2.02× (`canada`).
  Before the fifth decode round the same column was ahead on nine and
  behind on nine, and under v0.10.6 behind on 22 of 26. Its lead is where
  the document is structure the decoder can skip or find in bulk — unknown
  members, member names, `any` values — which is what an AVX2 structure
  scan is for, together with the duplicate-name checks json/v2 requires and
  `encoding/json`'s semantics do not; odjson's is where the work is in the
  values themselves (numbers, floats, text, `citm`'s integers) and behind
  a struct (`page-*`, `map-items-in`).

**The two-binary gap, seen from a third binary.** This run's reference rows
put sonic's encode at 1.17× on `twitter` and 1.05× on `small`, where the
tables at the top of this page read 1.16× / 1.07× and `bench/ab` 1.16× /
1.09×: on this sitting the three binaries agree, and the `small` encode
over sonic is level-to-narrow in all of them. On 2026-09-14 they did not. In that run the
reference rows put sonic's encode at 1.15× on `twitter` and level on `small` (1.01×), where
the tables then read 1.23× / 1.27× and `bench/ab` 1.19×
/ 1.23×. To see which side moved, the same rows were run at `-count 20`
from that binary and from `bench/plain`'s and `bench/gen`'s, in one sitting:
odjson's rows are within 3% across binaries (`twitter` 89.7 µs there, 97.2
in `gen`; `small` 260.6 ns against 257.6), and sonic's are 13–15% lower
there than in `plain` (`twitter` 106.3 µs against 120.0; `small` 267.6 ns
against 312.8; `ConfigStd` 127 µs / 351 ns against 141 µs / 384 ns). So
that binary read the `twitter` encode at 1.19× — the figure the
positioning already hedges to — and the `small` encode at 1.03×, which no
figure hedged to. The cause is not established. The obvious candidate is
GC pacing — this binary keeps all 27 decoded documents live, so a cycle
comes far less often per allocated byte than in `plain`'s — and it is a
first-order term for both libraries: `GOGC=800` against the default, each
in its own binary at `-count 10`, moves sonic's `twitter` / `small` encodes
−21% / −17% (120 → 94.7 µs, 314 → 261 ns), odjson's −19% / −13% (100 →
80.8 µs, 264 → 230 ns) and `json/v2`'s reflection −6% / −5%. But it does
not explain this binary on its own: here sonic's rows sit where `plain`'s
do at `GOGC=800` while odjson's sit where `gen`'s do at the default, and a
pacing effect would have moved both. What stands is that the GC's share of
an encode row (13–21% for either library) is larger than the `small`
margin between them, and that the `small` encode margin over sonic is the
one README claim a third binary does not reproduce; the decode rows (1.40×
/ 1.87× here) and every other library are unaffected.

The raw output of the run is not committed; the pivot that produced the
tables is `benchstat -filter '-/side:gen OR /lib:json-v2' -col /lib,/side
-row .name,/shape` over it, with the median rather than benchstat's centre.

### What the characteristic shapes say

The shapes above vary the *document* — its size, its whitespace, where the
generated value sits. The characteristic shapes, added 2026-09-15, vary one
*value kind* at a time: 1024 values per document, one spelling or one data
form in each, so a row is attributable. `numbers` remains the mixed
document, which is what a real payload looks like and what no measurement
can be attributed to.

The run: the 2026-09-30 `bench/shapes` sitting described under "The other
libraries on the shapes" — one process at `-count 6`, `perf/decode-round5`
at `ea59374` with go-json v0.11.1, the rows whose spread passed 10% re-run
at `-count 20` beside odjson's. Medians of the six; the ratio is the
library's own time over odjson's under `json/v2` (`lib=json-v2/side=gen`),
so anything under 1× means the library is faster. The reference rows are
the ones that section quotes: `twitter` encode 1.17× over sonic and decode
1.38×, `small` encode level (1.05×) and decode 1.80×.

**Marshal**, library over odjson (json/v2):

| shape | odjson, absolute | encoding/json | json/v2 | sonic | sonic-std | go-json | json-iterator | segmentio | jettison | sonnet | easyjson |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `int-small` | 5.42 µs | 1.95× | 1.95× | 0.63× | 0.66× | 1.41× | 0.88× | 1.20× | 1.50× | 1.52× | 1.66× |
| `int-18` | 12.39 µs | 1.52× | 1.55× | 0.46× | 0.50× | 1.33× | 1.21× | 1.17× | 1.24× | 1.30× | 1.36× |
| `int-large` | 12.32 µs | 1.64× | 1.64× | 0.49× | 0.54× | 1.59× | 1.44× | 1.35× | 1.27× | 1.56× | 1.39× |
| `uint-large` | 11.81 µs | 1.67× | 1.68× | 0.55× | 0.60× | 1.51× | 1.50× | 1.30× | 1.31× | 1.49× | 1.42× |
| `float-short` | 12.50 µs | 2.91× | 2.91× | 1.38× | 1.42× | 2.78× | 2.72× | 2.60× | 2.60× | 2.95× | 2.86× |
| `float-full` | 28.37 µs | 1.53× | 1.54× | 0.79× | 0.81× | 1.43× | 1.40× | 1.37× | 1.35× | 1.52× | 1.49× |
| `float32` | 28.96 µs | 1.17× | 1.16× | 0.54× | 0.55× | 1.07× | 1.03× | 0.96× | 0.96× | 1.12× | 1.09× |
| `float-exp` | 28.40 µs | 1.35× | 1.37× | 0.73× | 0.76× | 1.25× | 1.25× | 1.17× | 1.18× | 1.35× | 1.30× |
| `text-ascii-short` | 6.59 µs | 3.65× | 3.66× | 1.14× | 1.19× | 1.58× | 2.11× | 1.38× | 2.82× | 1.90× | 2.30× |
| `text-cjk-short` | 20.10 µs | 1.65× | 1.64× | 0.39× | 0.44× | 1.51× | 1.29× | 1.31× | 1.21× | 1.26× | 1.22× |
| `bool-array` | 1.72 µs | 8.10× | 8.07× | 1.00× | 1.11× | 2.09× | 1.81× | 1.45× | 1.61× | 3.46× | 2.95× |
| `null-array` | 3.63 µs | 4.80× | 4.81× | 1.12× | 1.17× | 1.84× | 1.41× | 2.10× | 1.79× | 3.22× | 2.25× |
| `array-nested` | 6.05 µs | 2.12× | 2.12× | 0.63× | 0.67× | 1.40× | 0.92× | 1.13× | 1.44× | 1.56× | 1.55× |
| `obj-record` | 13.99 µs | 5.60× | 5.55× | 1.37× | 1.45× | 1.55× | 3.66× | 2.17× | 3.99× | 2.88× | 2.77× |
| `obj-map` | 72.07 µs | 2.97× | 1.99× | 0.85× | 1.30× | 1.23× | 3.11× | 1.97× | 2.20× | 1.94× | 0.93× |
| `obj-long-names` | 18.42 µs | 4.53× | 4.51× | 1.26× | 1.39× | 1.37× | 4.09× | 1.94× | 3.27× | 2.43× | 2.35× |
| `map-string-1k` | 41.20 µs | 3.97× | 2.03× | 0.65× | 1.78× | 2.03× | 4.84× | 3.28× | 3.97× | 3.11× | 1.18× |
| `map-int-1k` | 38.51 µs | 3.77× | 1.81× | 0.59× | 1.79× | 2.09× | 4.61× | 4.87× | 3.80× | 3.06× | 1.09× |
| `deep-nest` | 7.29 µs | 9.67× | 10.04× | 2.18× | 2.24× | 2.94× | 4.94× | 4.20× | 4.68× | 3.99× | 2.51× |
| `empties` | 10.62 µs | 3.42× | 3.33× | 0.51× | 0.54× | 1.97× | 9.48× | 2.08× | 1.32× | 3.23× | 1.85× |

**Unmarshal**, library over odjson (json/v2):

| shape | odjson, absolute | encoding/json | json/v2 | sonic | sonic-std | go-json | json-iterator | segmentio | sonnet | easyjson |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| `int-small` | 6.89 µs | 4.38× | 3.60× | 1.33× | 1.34× | 1.12× | 2.01× | 1.57× | 2.27× | 3.31× |
| `int-18` | 12.77 µs | 3.72× | 2.87× | 1.50× | 1.51× | 1.36× | 1.83× | 1.43× | 1.40× | 3.36× |
| `int-large` | 14.33 µs | 3.95× | 2.95× | 1.52× | 1.56× | 1.36× | 1.88× | 1.62× | 1.49× | 3.40× |
| `uint-large` | 15.88 µs | 3.30× | 2.42× | 1.61× | 1.62× | 1.33× | 1.67× | 1.42× | 1.31× | 2.86× |
| `float-short` | 9.24 µs | 6.45× | 5.15× | 1.51× | 1.51× | 1.21× | 1.97× | 3.25× | 2.53× | 3.80× |
| `float-full` | 12.18 µs | 7.92× | 6.14× | 2.15× | 2.15× | 1.98× | 9.09× | 4.60× | 2.82× | 5.23× |
| `float32` | 10.67 µs | 6.20× | 4.90× | 1.43× | 1.43× | 1.16× | 1.84× | 3.24× | 2.53× | 3.68× |
| `float-exp` | 15.27 µs | 6.57× | 5.20× | 1.88× | 1.90× | 2.17× | 7.96× | 4.12× | 2.41× | 4.51× |
| `float-exp-input` | 11.13 µs | 6.31× | 5.00× | 1.68× | 1.69× | 1.35× | 5.89× | 3.45× | 2.95× | 4.10× |
| `text-ascii-short` | 14.81 µs | 4.09× | 3.12× | 1.20× | 1.92× | 1.01× | 2.17× | 1.76× | 1.75× | 2.35× |
| `text-cjk-short` | 24.49 µs | 3.18× | 2.15× | 0.74× | 1.25× | 1.14× | 1.36× | 2.75× | 1.89× | 1.44× |
| `bool-array` | 2.24 µs | 10.58× | 7.99× | 1.97× | 2.00× | 2.31× | 6.16× | 1.98× | 4.29× | 5.00× |
| `null-array` | 9.54 µs | 4.99× | 4.31× | 1.66× | 1.64× | 1.32× | 2.31× | 2.14× | 2.75× | 2.68× |
| `array-nested` | 7.68 µs | 5.70× | 4.85× | 1.93× | 1.94× | 1.49× | 2.85× | 2.34× | 3.02× | 3.11× |
| `obj-record` | 42.06 µs | 4.26× | 3.41× | 2.05× | 2.99× | 1.00× | 2.85× | 1.73× | 1.96× | 2.36× |
| `obj-map` | 152.63 µs | 2.20× | 1.96× | 0.86× | 1.22× | 0.75× | 1.73× | 1.09× | 1.59× | 1.37× |
| `obj-long-names` | 40.23 µs | 5.15× | 3.97× | 2.28× | 3.20× | 1.37× | 3.62× | 2.10× | 3.00× | 2.69× |
| `map-string-1k` | 100.82 µs | 2.00× | 1.73× | 0.74× | 1.07× | 1.00× | 1.53× | 1.00× | 1.37× | 1.13× |
| `map-int-1k` | 85.38 µs | 1.93× | 1.69× | 0.81× | 0.98× | 1.03× | 1.46× | 1.23× | 1.39× | 1.16× |
| `deep-nest` | 22.52 µs | 6.25× | 5.30× | 2.39× | 2.42× | 1.89× | 2.74× | 2.46× | 2.75× | 2.91× |
| `empties` | 32.89 µs | 4.97× | 4.67× | 1.73× | 1.79× | 1.40× | 2.09× | 20.03× | 3.11× | 2.29× |

jettison encodes only and simdjson-go has no walk for these types, so
neither has a column.

#### The nineteenth digit was a cliff

`odjsonrt.ParseDecimal` accumulated an integer literal in one pass while it
scanned for the end, and declined at **more than eighteen digits**, where the
value could exceed an `int64`; `parseIntSlow` then re-scanned with
`numberLiteral` and handed the bytes to `strconv.ParseInt`. Nineteen digits
read 4.2× slower than eighteen and put odjson behind nearly every library,
the `json/v2` reflection it is built on included (0.83× / 0.68× on
`int-large` / `uint-large`, in the 2026-09-29 sitting). The cliff was not a
semantic requirement but a width the accumulator was cut at, and nineteen
digits cannot overflow a `uint64` accumulator. **The fifth decode round took
it** (see "The fifth decode round" under "Measured and rejected"):
`ParseDecimal` accumulates nineteen digits and tests the value against the
type once at the end, and `ParseUnsigned` takes the twentieth digit a
`uint64` has room for with a check on that digit alone. Per value, now:

| shape | digits | odjson | next library |
| --- | --- | --- | --- |
| `int-small` | 1–3 | **6.7 ns/value** | go-json 7.6 |
| `int-18` | 18 | **12.5 ns/value** | go-json 17.0 |
| `int-large` | 19 + sign | **14.0 ns/value** | go-json 19.1 |
| `uint-large` | 20 | **15.5 ns/value** | sonnet 20.3 |

The fastest decode of any library on all four; nineteen digits cost what
eighteen do. The encode side was never affected (1.64× / 1.68× over
`json/v2`, since `AppendInt` is width-driven and has no such boundary).

#### Floats: the short decimal and the exponent are odjson's, and now `float32`

The float rows are where the canada round (PR #42) and the short decimal
path show up as the largest margins in this file. Decoding, odjson is ahead
of every library on `float-short` (1.51× over sonic, 5.15× over `json/v2`),
`float-full` (2.15× / 6.14×), `float-exp` (1.88× / 5.20×) and
`float-exp-input` (1.68× / 5.00×) — the last being a document no encoder
here produces, spelled by hand as `1.234567e+02`, which confirms the
one-pass Eisel-Lemire parser is not tuned only to the spellings odjson
itself writes. Encoding, only `float-short` beats sonic (1.38×); full
precision and exponents go to sonic by 0.79× and 0.73×.

`float32` was the exception in both directions until the fifth decode
round: `ParseSimpleFloat` took the `float32` branch only when the mantissa
was below `1<<24` and the fraction within `pow10f32`, and declined an
exponent outright, so a value needing nine significant digits went to
`strconv`, and the decode read 0.56× against sonic and 0.46× against
go-json. It now takes the same two steps the float64 arm takes, at 24 bits
— one exact float32 operation when both parts are exact, and otherwise the
Eisel-Lemire product cut at 25 bits, with the same declines — so the
result is what `strconv.ParseFloat(s, 32)` returns, rounded once to the
nearest float32 and never through a float64 (a float64 rounded again to
float32 is the double-rounding trap). The decode now reads 1.43× over
sonic, 1.16× over go-json and 1.84× over json-iterator. The encode side
stays sonic's (0.54×).

#### Strings: per byte against per string

The `text-*` rows at 80 bytes a line and the two `-short` rows at ~8 bytes
separate the two costs. On long ASCII lines sonic's copy wins (odjson
0.73×, from 0.62× before the fifth round judged a long string before
copying it); on short ones odjson is ahead (1.14×), because what odjson
removed is the per-string overhead and what sonic has is a wider copy.
Multibyte encoding is sonic's throughout — `text-cjk` 0.29×, 0.38× against
`sonic-std` — which the `twitter` row (1.17× odjson) does not contradict:
twitter is 616 KiB of structure and ASCII around its Japanese text, and the
`text-*` documents are nothing but the text.

Decoding, the default `sonic` row wins `text-cjk-short` (0.74×) and loses
`text-ascii-short` (1.20×), and `sonic.ConfigStd`, which validates UTF-8 the
way the generated decoder must, is 1.92× and 1.25×. Where a text row and its
`sonic-std` counterpart disagree by that much, the difference is
validation, not speed.

#### Struct against map, on identical bytes

`obj-record` and `obj-map` are the same 42383 byte document: 128 rows of
sixteen short strings, read once as `[]Rec` and once as
`[]map[string]string`. Everything the generator does rests on knowing the
member names at compile time, and this pair prices that knowledge:

| | encode | decode |
| --- | --- | --- |
| `obj-record` (struct) | 13.99 µs | 42.06 µs |
| `obj-map` (map) | 72.07 µs | 152.63 µs |
| the map's cost | **5.2×** | **3.6×** |

The generated codec's margin goes with it. On `obj-record` odjson is 5.55×
over `json/v2` encoding and 3.41× decoding; on `obj-map` it is 1.99× and
1.96×. On a document that is nothing but a dictionary (`map-string-1k`,
`map-int-1k`) it is ahead of plain `json/v2` on both sides (2.03× / 1.81×
encoding, 1.73× / 1.69× decoding), ahead of easyjson (1.18× / 1.09×) and of
`sonic.ConfigStd` (1.78× / 1.79×), and behind default sonic on the encode
(0.65× / 0.59×), which neither sorts nor validates.

#### The generated map encoder sorted, and the sort was the whole deficit

Until the fifth decode round the dictionary encodes were *behind* plain
`json/v2` (0.82× / 0.67× in the 2026-09-29 sitting), and the loss had a
single cause: `internal/codegen`'s `KindMap` arm emitted `slices.Sort` over
the keys in every mode, where `encoding/json/v2` writes members in map
iteration order unless asked for `Deterministic` output. Sorting
`map-string-1k`'s 1024 UUID-shaped keys cost **28.9 µs** on this machine
(28.2 ns/key; measured on 2026-09-15), against an 18.9 µs deficit to
`json/v2` on that row — the whole of it — and a generated `MarshalJSONTo`
was behaving as though `jsonv2.Deterministic(true)` were always in force,
where the semantics table below says it follows `encoding/json/v2`'s rules.

**The fifth decode round's encode sitting made the change**: the generated
encoder sorts unless the mode is `ModeV2`, a plain json/v2 Marshal on the
direct path, whose options are known not to ask for Deterministic output;
`ModeV2HTML`, encoding/json's Marshal, carries that flag and keeps the
sort, and so does the public path, which cannot see the options.
`map-string-1k` **−61%**, `obj-map` **−34%**, `map-items-in` −9% in that
round's A/B (n=6); the dictionary encode now reads 41.2 µs against
`json/v2`'s 83.6. The runtime's `appendAny`, which encodes an `any`-held
map, was made to sort under `ModeV2HTML` in the same commit and put back:
`ModeV2HTML` is what encoding/json's Marshal makes of the public path's
output, which writes those members in iteration order, and the sort cost
encoding/json's `twitter` encode 12% on `user_mentions`.

A `map[string]T` in a hot type still gives up most of what odjson is for
against a struct — the 5.2× and 3.6× above — and the one place that costs
nothing to fix is the type declaration.

Member *name length*, by contrast, is nearly free: `obj-long-names` carries
the same values under 24 byte names, doubling the document to 83 KB. That
costs odjson 32% more to encode (18.42 µs against 13.99) and nothing at all
to decode — 40.23 µs against `obj-record`'s 42.06, level within the run's
spread, because the name decision tree reaches its verdict on the first
bytes either way. Every other library pays for the longer names on both
sides: relative to odjson, sonic goes 1.37× → 1.26× encoding but 2.05× →
2.28× decoding, `sonic-std` 2.99× → 3.20×, json-iterator 2.85× → 3.62×,
`json/v2` 3.41× → 3.97×.

#### The remaining data forms

- **Depth is odjson's best structural row.** `deep-nest`, 32 chains of 32
  nested objects, is 10.04× over `json/v2` encoding and 5.30× decoding,
  2.18× and 2.39× over sonic. A nested object is a generated call in a
  generated call, where a reflection encoder re-enters its dispatch.
- **Keywords are nearly free to write.** `bool-array` encodes 8.07× faster
  than `json/v2` and level with sonic (1.00×), which is the codegen fusion
  of bool members (the second encode round) on a document that is all bool.
  `null-array` is 4.81× and 1.12×.
- **Nesting an array costs about as much as the values in it.** The same
  1024 short integers cost 5.42 µs flat (`int-small`) and 6.05 µs in 128
  rows of 8 (`array-nested`) to encode, 6.89 µs and 7.68 µs to decode: a
  bracket pair and a slice per row is roughly 11–12%.
- **Two outliers belong to other libraries, not to odjson.** json-iterator
  encodes `empties` at 9.48× with 4098 allocations — one per empty value —
  and segmentio decodes it at 20.0×, 659 µs for a 9 KB document. Neither
  is a shape the tables at the top of this page would have found.
- **odjson under sonic and go-json is mostly a loss**, as "The two
  third-party libraries" says. The exceptions are where odjson's own codec
  is far ahead of theirs: under sonic, the `obj-long-names`, `deep-nest`,
  `obj-record`, `empties`, `float-exp` and `float-full` decodes
  (1.06–1.45×); under go-json v0.11.1, the `float-short` and `deep-nest`
  encodes (1.61×, 1.10×) and the `deep-nest` and `empties` decodes (1.38×,
  1.16×). The worst is sonic+odjson on the `map-int-1k` encode, 5.6×
  sonic's own time, and go-json+odjson on the `float32` decode, 1.9×
  go-json's.

The raw output of the run is not committed; it was produced with the
`bench/shapes` command in [`bench/README.md`](../bench/README.md#shapes),
filtered to these shapes, and pivoted on the median rather than benchstat's
centre.

## Which semantics a generated method follows

Each method follows the rules of the interface it implements, rather than
imposing one set on both:

| | `MarshalJSON` / `UnmarshalJSON` | `MarshalJSONTo` / `UnmarshalJSONFrom` |
| --- | --- | --- |
| nil slice / map / `[]byte` | `null` | `[]` / `{}` / `""` |
| `omitempty` on `0` or `false` | omitted | kept |
| HTML characters, U+2028/9 | escaped | not escaped |
| array length mismatch (decode) | padded or truncated | rejected |
| case-insensitive member match (decode) | opt-in (`-case-insensitive`) | no |
| `null` into a scalar, struct, `time.Time` or `,string` field (decode) | left untouched | zeroed |
| map member order | sorted by name | sorted by name |

**Which column a call site lands in is the host library's choice, not
odjson's.** `encoding/json/v2` prefers `MarshalJSONTo` when a type offers
both, and on Go 1.27 `encoding/json` is `encoding/json/v2` — so both standard
library packages take the right-hand column for generated types. The left-hand
column is what a `GOEXPERIMENT=nojsonv2` build sees, and what any library that
only knows `json.Marshaler` gets. If your `encoding/json` call sites depend on
v1's spellings — `null` for a nil slice, a zero dropped by `omitempty`, a
case-insensitive member match — that is the one thing generating a codec does
change, and `-case-insensitive` covers the last of the three.

The map row followed its interface's rules from the fifth decode round on.
`encoding/json/v2` leaves map members in iteration order unless asked for
`Deterministic` output; `odjsonAppend` sorted them in every mode until
then, a departure that kept generated output byte-stable whichever method
ran, at the cost of the sort on every map (see "The generated map encoder
sorts"). It now sorts where the caller's options ask for it or cannot be
seen — under `encoding/json`, whose defaults include `Deterministic`, and
on the public path, which the options do not reach — and writes iteration
order under a plain `json/v2` Marshal, as `json/v2` itself does. A golden
file made from a plain `json/v2` Marshal of a map was never stable; one
made with `Deterministic(true)` takes the public path and stays sorted;
one made by encoding/json stays sorted.

This is verified, not asserted: `internal/testfixture/v2parity` decodes the same
documents into a generated type and an identical reflection-only type and
requires `json/v2` to produce the same bytes for both, and the JSON Test Suite
runs through the generated `UnmarshalJSONFrom` against `json/v2`'s own decoder
for all 318 cases.

## The `-direct` functions

Not to be confused with **the direct path** above, which is how the four
standard methods reach into `jsontext`'s buffers. `-direct` is a generator
flag, off by default, that emits a second entry point per struct type `T`:

```go
func MarshalT(v *T) ([]byte, error)
func AppendT(dst []byte, v *T) ([]byte, error)
func UnmarshalT(data []byte, v *T) error
```

They call the same `odjsonAppend` and `odjsonParseV2` the methods call. What
they remove is everything `encoding/json` does around that call, and — because
they never touch `odjsonrt/direct.go` — they keep their speed under
`-tags odjson_safe` and on a Go minor the direct path has not been verified
against.

What they cost is the property everything else here protects: a call site
written against `MarshalT` stops compiling once the generated file is deleted,
where one written against `json.Marshal` just goes back to the library's own
speed. That is why the flag is off by default and why `README.md` gives it one
row of the flag table rather than a section — an unchanged `json.Marshal` over
`encoding/json/v2` is how odjson is meant to be used, and this page is where
the alternative is spelled out.

The chart is `bench/direct`'s numbers — the like-for-like ones, from the
per-process runs the next section explains. Regenerate it with
`cd bench && go run ./chart -chart direct`. It draws `MarshalT` and
`UnmarshalT` only: `AppendT` writes into a buffer the caller keeps, so a bar
of its own beside one that allocates would invite a comparison that is not
there. Its numbers are two sections down.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/direct-dark.svg">
  <img alt="Time per operation, lower is better. Both rows run the same generated codec on the same bytes. Marshal large 616 KiB: json/v2 + odjson 106 µs, MarshalT 105 µs (no significant difference, p=0.394). Marshal medium 13 KiB: 2924 ns, MarshalT 2749 ns (1.06× faster). Marshal small 365 B: 275 ns, MarshalT 209 ns (1.32× faster). Unmarshal large 616 KiB: 401 µs, UnmarshalT 397 µs (no significant difference, p=0.240). Unmarshal medium 13 KiB: 8914 ns, UnmarshalT 8722 ns (1.02× faster). Unmarshal small 365 B: 596 ns, UnmarshalT 471 ns (1.27× faster)." src="assets/direct-light.svg" width="912">
</picture>

The two tables below are a different measurement from the chart: they are
`bench/gen`, where the generated file carries the default `-escape-html` and
the comparison against `encoding/json` is the one that can be made. Measured
on the AMD Ryzen 9 7950X, go1.27.1, `-count 6` through `benchstat`. Every row
runs the identical generated codec; the only variable is how the call reaches
it.

**Against `encoding/json`** — the like-for-like comparison, since both write
`ModeV2HTML` bytes:

| | Marshal | Unmarshal |
| --- | --- | --- |
| `twitter` | 116.6 µs → 115.3 µs (~, p=0.24) | 1149.0 µs → 394.8 µs (**−65.6%**) |
| `medium` | 3.239 µs → 3.049 µs (−5.9%) | 24.85 µs → 8.41 µs (**−66.2%**) |
| `small` | 272.4 ns → 210.3 ns (−22.8%) | 1459.5 ns → 491.1 ns (**−66.4%**) |

Allocations are identical on every row, to the byte.

**Against `encoding/json/v2`:**

| | Marshal | Unmarshal |
| --- | --- | --- |
| `twitter` | 97.8 µs → 115.3 µs (+17.8%) | 392.6 µs → 394.8 µs (~, p=0.31) |
| `medium` | 2.580 µs → 3.049 µs (+18.2%) | 8.628 µs → 8.410 µs (−2.5%) |
| `small` | 254.9 ns → 210.3 ns (−17.5%) | 613.4 ns → 491.1 ns (−19.9%) |

Three things to read out of that.

**The entry point costs a flat 50–140 ns**, not a percentage. `small` is where
it shows (−17.5% encode, −19.9% decode); `twitter` is where it disappears
(2 µs in 395). A `-direct` function is worth reaching for on small values in a
hot loop, and worth nothing on a large document.

**The decode side is the exception, and the reason was v1's flags.** (Since
the Go 1.28 round they no longer keep the decode off the direct path: json/v2's
validating pass is what is left of the gap, which a short run of six on
go1.27.3 put at −47% / −42% / −59%. The rest of this paragraph and the table
above are from before it.) Under
`encoding/json` the generated `UnmarshalJSONFrom` cannot take the direct path
— those flags allow what the strict parsers refuse — so it stays on the public
API path and pays for it. `UnmarshalT` has no flags to honour, so it goes
straight to `odjsonParseV2` with `strict` set. That is the same route
`encoding/json/v2` already takes, which is why the gain against `json/v2` is
only the entry point while the gain against `encoding/json` is **a factor of
three on every payload**.

That factor of three is the largest number `-direct` produces, and it is the
one to be most careful quoting: it is **not** a free speed-up of an existing
`encoding/json` call site, because `UnmarshalT` decodes under json/v2's rules.
A v1 call site that relied on a case-insensitive member match, on a duplicate
name being accepted, on an array being padded or truncated to fit, or on
`null` leaving a field untouched will *behave differently*, not merely faster.
Those are exactly the allowances that keep `UnmarshalJSONFrom` off the direct
path in the first place — which is to say the 3× and the semantics change are
the same fact seen from two sides, and `-case-insensitive` does not bridge it.
See "Which semantics a generated method follows" above.

**The `json/v2` Marshal row above is not like for like, and neither is its
ordering.** Taken at face value it says `MarshalT` is 17.8% *slower* than
`json/v2`'s Marshal on `twitter` — which cannot be right, since `MarshalT`
does strictly less than the call that reaches it. Two separate artefacts, both
measured out in `bench/direct`; see the next section.

### Why `MarshalT` builds in a pooled buffer

The obvious shape — allocate at `odjsonrt.SizeHint`'s size and append into it —
was measured and rejected:

| | `SizeHint` buffer | pooled + `bytes.Clone` |
| --- | --- | --- |
| `twitter` | 115.1 µs, 288 KiB | 115.3 µs, 256.8 KiB |
| `medium` | 3.10 µs, 10.0 KiB (measured alone) | 3.05 µs, 9.27 KiB |
| `small` | 203.1 ns, 416 B | 210.3 ns, 384 B |

Level on time, 7 ns worse on `small`, and taken for two reasons that are not
about time. A fresh allocation is handed out zeroed, so the encoder walks cold
memory; the pooled buffer is warm and the copy out of it allocates without
zeroing. And `SizeHint` carries an eighth of headroom and only ever grows,
which makes the allocation both larger than the library's and *shared between
every document of that type*: `twitter` and `medium` are the same Go type, so
in one process `twitter` left the hint at 256 KiB and `medium`'s `MarshalT`
then allocated 288 KiB per call and read **21.7 µs instead of 3.05 µs** —
seven times its real cost, in the benchmark `bench.yml` posts on every pull
request. The pooled form has no hint to share.

`MarshalJSON` still has the `SizeHint` shape, and the same question. It is the
default path, so answering it needs the pooled-layout procedure in
"Measurement notes" rather than one run; it is left open deliberately.

### `bench/direct`: the same bytes, and one row per process

`MarshalT` cannot be slower than a `json/v2` `Marshal` that reaches it: it is
the same `odjsonAppend`, the same pooled buffer, the same `bytes.Clone`
(`encoding/json/v2`'s `Marshal` is literally `GetBufferedEncoder` →
`marshalEncode` → `bytes.Clone(xe.Buf)`), minus the interface dispatch, the
option decoding and the encoder's own bookkeeping. When a measurement says
otherwise, the measurement is what to look at.

It was two things, and `bench/direct` — `gen`'s types generated with
`-direct -escape-html=false`, so `MarshalT` writes `ModeV2`, the exact bytes
`json/v2` writes, with `TestDirectMatchesJSONV2` requiring it — takes them
apart.

**The escaping, worth 18 µs on `twitter`.** The identical `AppendT`, same
payload, same generated code, differing only in the mode:

| | `ModeV2HTML` (`bench/gen`) | `ModeV2` (`bench/direct`) |
| --- | --- | --- |
| `twitter` | 76.13 µs | **58.56 µs** |
| `medium` | 1.694 µs | **1.096 µs** |
| `small` | 123.5 ns | **107.3 ns** |

So under the default `-escape-html`, `MarshalT` is doing work the `json/v2`
row beside it is not, and their ratio is not the entry point.

**Benchmark ordering, worth about 5%.** In one process `json/v2`'s rows run
first and `odjson-direct`'s last, on a heap the earlier rows have churned at
257 KiB per iteration. Running each row in its own process, interleaved, moves
`twitter` by 4.7% and `medium` by 5.7% — larger than the 3–4% layout noise in
"Measurement notes", and in a fixed direction. **Quote a `-direct` encode row
only from a per-process run.**

With both removed — identical bytes, one row per process, interleaved,
`-count 6` through `benchstat`:

| | `json/v2` + odjson | `MarshalT` | |
| --- | --- | --- | --- |
| `twitter` | 106.3 µs ± 5% | 104.9 µs ± 4% | ~ (p=0.394) |
| `medium` | 2.924 µs ± 2% | **2.749 µs** ± 2% | −6.0% (p=0.002) |
| `small` | 275.2 ns ± 2% | **208.7 ns** ± 1% | −24.2% (p=0.002) |

Never slower, and faster by exactly as much as the entry point is worth
relative to the document: invisible at 257 KiB, a quarter of the call at 344
bytes. The decode side, given the same treatment:

| | `json/v2` + odjson | `UnmarshalT` | |
| --- | --- | --- | --- |
| `twitter` | 400.9 µs ± 1% | 396.9 µs ± 2% | ~ (p=0.240) |
| `medium` | 8.914 µs ± 1% | **8.722 µs** ± 2% | −2.15% (p=0.002) |
| `small` | 596.4 ns ± 2% | **471.0 ns** ± 2% | −21.0% (p=0.002) |

Allocation counts are identical on all three (475 / 18 / 6) and the bytes
differ by 0.2%, which is the decoder's own scratch and not the entry point.
Reading the saving in nanoseconds rather than per cent is what makes the three
rows one number: 125 ns on `small`, 192 ns on `medium`, and on `twitter` a
4 µs difference that a 1–2% spread cannot resolve. **The entry point is a
constant, so the percentage is really a statement about the document.**

Unlike the encode rows, the decode ones barely move under isolation — in a
single process they read ~ / −2.3% / −20.6%. Two effects cancel: the heap the
earlier rows churned costs the later one, and the `json/v2` rows running first
warm the slab and the string cache that both sides share.

The `bench/gen` tables further up have `odjson-direct` running last too, which
makes their encode figures against `encoding/json` conservative in the same
direction. The −66% decode rows are far too large for it to matter.

### `AppendT` is the encode win

At identical bytes, against the `json/v2` `Marshal` that reaches the same
encoder:

| | `AppendT` into a kept buffer | `json/v2`'s Marshal | |
| --- | --- | --- | --- |
| `twitter` | **58.56 µs**, 0 allocs | 106.3 µs, 1 alloc, 256.7 KiB | 1.82× |
| `medium` | **1.096 µs**, 0 allocs | 2.924 µs, 1 alloc, 9.27 KiB | 2.67× |
| `small` | **107.3 ns**, 0 allocs | 275.2 ns, 1 alloc, 384 B | 2.57× |

Everything `MarshalT` spends above `AppendT` is the result buffer — a 257 KiB
allocation and the copy into it, about 46 µs on `twitter`, which `json/v2`
pays too and neither can avoid while returning a `[]byte`. A caller that keeps
a buffer pays for the encoder and nothing else, and that is where `-direct`
stops being a few per cent and becomes a factor.

`BenchmarkAppendDirect` is deliberately not a `Marshal` row, in either
package, because every row there allocates what it returns.

## The two third-party libraries

sonic and go-json honour `json.Marshaler` and `json.Unmarshaler` too, so the
generated methods do reach them — the file compiles and behaves correctly
under both. They are in the README as the **yardstick**, not as targets:
odjson does not make them faster, and the reason is arithmetic rather than
tuning, which is why their "with odjson" columns are absent from the
benchmark tables rather than merely unflattering.

The same holds for the three hosts added on 2026-09-14. json-iterator,
segmentio/encoding and jettison honour the v1 interfaces, so
`TestGeneratedMatchesReflection` in `bench/gen` proves the generated bytes
reach them unchanged, and `bench/ab` measures each with and without the
generated methods in one process (`-count 5`, the 2026-09-30 run):
json-iterator's `twitter` encode is 2.37× faster with odjson attached (175 vs
415 µs — it writes a marshaler's bytes without re-scanning them) and its
`small` encode 1.68×, but its decodes are 1.15–1.2× slower on all three
payloads; segmentio's decodes are 1.23× / 1.18× / 1.36× faster with odjson
and its encodes 3.0×–3.1× slower on `twitter` and `small`, since it re-parses
what a marshaler returns; jettison's encodes are 2.5×–2.8× slower for the
same reason. Their `medium` encodes over generated types read worse still
(3.1×, 10.6× and 6.6×), and
that is an artefact worth knowing about: `bench/ab` runs `twitter` before
`medium` in one process, and `odjsonrt.SizeHint` remembers the largest
encoding a type has produced, so every `medium` `MarshalJSON` after that
allocates a `twitter`-sized buffer (305 KB/op against 9.5 KB). None of this
moves the positioning: like sonic and go-json, these three stay as they ship
in the tables, and no "with odjson" column is added for them.

`bench/floor` measures what a library charges for routing through those
interfaces at all: its marshaler returns an already encoded document and its
unmarshaler discards its input, so the codec behind the interface costs
**nothing**. That is a lower bound for any possible implementation.

| `twitter` / `small` | interface floor | the library's own path | room left for a codec | odjson's codec through it |
| --- | --- | --- | --- | --- |
| sonic Marshal | 105 µs / 395 ns | 113 µs / 292 ns | 8 µs / **none** | 145 µs / 274 ns |
| go-json Marshal | 379 µs / 702 ns | 194 µs / 373 ns | **none** / **none** | 145 µs / 294 ns |
| sonic Unmarshal | 277 µs / 378 ns | 523 µs / 993 ns | 246 µs / **615 ns** | 401 µs / **561 ns** |
| go-json Unmarshal | 245 µs / 253 ns | 403 µs / 544 ns | 158 µs / 291 ns | 392 µs / 507 ns |

(go-json's rows are v0.11.1's, measured 2026-09-30 with everything else in
this table; under v0.10.6 its unmarshal floor was 497 µs / 322 ns against its
own 657 µs / 775 ns, and odjson's decoder fitted the `small` room.)

(The last column is that library's measurement over generated types minus its
own floor, so it is odjson's share as that host sees it; the two hosts do not
agree exactly, because each does a different amount of work around the call.)

On the marshal measurements the interface floor is at or above what sonic and
go-json cost without it: a `MarshalJSON` that costs literally zero still
loses, because the library has to make an interface call and then re-scan and
copy bytes it did not produce itself (sonic validates the bytes unless told
not to; go-json compacts them unconditionally). No amount of code generation
changes that, and the 8 µs sonic leaves on `twitter` is 7% of what its own
JIT encoder spends.

Decoding is the one place sonic gains, and only on small documents: on
`small` odjson's decoder fits inside the room sonic leaves, and `bench/ab`
confirms it in one process — sonic 1019 → 935 ns. go-json no longer gains
anywhere: v0.11.1 halved its unmarshal floor, but its own decoder got faster
by more, so the `small` room (291 ns) is now smaller than odjson's share
through it (507 ns), and `bench/ab` reads go-json 568 → 764 ns. On `twitter`
the decoder would have to be 1.6× and 2.5× faster than it is through those
hosts; fitting sonic's 246 µs of room means decoding the document 2.1× faster
than sonic's own JIT-compiled SIMD decoder does, and go-json's 158 µs 2.6×
faster than go-json's. That is not a tuning target for a pure Go decoder,
even one that is already 1.34× ahead of sonic under `json/v2`, where it reads
the bytes out of the coder's buffer instead of being handed them twice.

The model is not a guess: `library + odjson = odjson's own codec + floor`
holds on every row, to within the drift between the two processes each row is
built from. sonic's marshal of `twitter` measures 249 µs against a floor of
105 µs; go-json's 524 µs against 379 µs; sonic's unmarshal 678 µs against
277 µs. The floor is real, and it is additive.

So if you are on sonic or go-json, this is the honest summary: odjson has
nothing to offer you but a small-document decode on sonic, and nothing at all
on go-json. What the README's chart says
instead is that `encoding/json/v2` **with** odjson lands in the same
neighbourhood as those libraries without them — which is the case for not
taking on a third-party codec in the first place.

If you nonetheless run generated types through sonic, tell it that a
`json.Marshaler`'s output needs no re-validation:

```go
var api = sonic.Config{
	NoValidateJSONMarshaler: true, // odjson's output is already valid JSON
	NoValidateJSONSkip:      true, // and it validates the members it skips
}.Froze()
```

| sonic over generated types | default config | trusting config |
| --- | --- | --- |
| Marshal `twitter` | 249 µs | **190 µs** |
| Marshal `small` | 669 ns | **352 ns** |
| Unmarshal `twitter` | 678 µs | **503 µs** |
| Unmarshal `small` | 939 ns | **633 ns** |

Do **not** also set `CompactMarshaler`: it sounds right for odjson's
always-compact output, but it measures 1.7× *slower* than sonic's default and
2.3× slower than the trusting config above — 520 µs on `twitter`, against
303 µs and 230 µs measured beside it in a run of its own.

## Float formatting

`strconv.AppendFloat(v, 'f', -1, 64)` on a full precision coordinate
measured 33 ns on the 7950X, and a profile of it put the shortest-digit
search itself (Go 1.27's unrounded scaling, `internal/strconv/uscale.go`)
at 20% of that: the rest was `formatBase10` writing digits two at a time
into a scratch buffer, `setDigits` trimming them, and `fmtEFG` copying them
into the output one `append` per byte. The literature on the search
(Ryu, Schubfach, Dragonbox, Tejú Jaguá) would have shaved the 20%;
`odjsonrt/ftoa.go` keeps the same search, done in 6.7 ns with a 701 entry
table (the same range `strconv` covers; the fixed-notation range alone
would need 30), and replaced the 80%. In the
`odjsonrt` benchmarks (Ryzen 9 7950X, Go 1.27.1):

| values | before | after |
| --- | --- | --- |
| 1024 full precision coordinates (`AppendFloatFull`) | 44 ns each (12 of them the short path declining, 32 `strconv`) | 27 ns each (2 of them the one-place round a coordinate pays before the gate turns it away); 25 ns since the canada round below, and 32 rather than 34.5 on the file itself |
| `40.8`, `-0.1`, `0.1`, `12.99`, `139.69171` (`AppendFloatShort`) | 12 ns each | 10.6 ns each |
| 1024 values in exponent notation, magnitudes 1e-300 to 1e300 (`AppendFloatExp`) | 27 ns each (`strconv`) | 24 ns each |

What it does, and what was measured on the way there:

- **The search is the paper's**, 2–3 128-bit multiplications by a rounded-up
  power of ten with two fraction bits and a sticky bit, and `pow10gen.go`
  writes the 701 entries (p from −350 to 350) the way `strconv`'s generator
  writes its 696; the fixed-notation range alone would need 30. The same
  search serves exponent notation (|v| below 1e-6 or at least 1e21,
  subnormals included, written by a byte loop since a document rarely
  holds one) and `float32`, with the 23 bit mantissa and the wider interval
  of its own. A `float32` skips the short decimal path below: that path
  proves a decimal at float64 precision, and a float32 can have a shorter
  one (1048576.25 is the float32 `1048576.2`). The exponent writer is the
  fixed writer's scratch scheme with the point at a fixed place and the
  exponent's sign and one to three digits assembled in a word without
  branches; a first version that aligned the digit words in registers
  with a funnel shift measured 24 ns for the writer alone, against 15.
- **The digits become ASCII eight at a time** with three multiplications
  (`digits8`: halves, quarters, digits, each split masked so that the shift
  does not mix the lanes), verified against `strconv` on all 10^8 inputs.
- **Nothing shifts a digit into place.** A first writer aligned the 17 digit
  string and spliced the point in with masks and funnel shifts, all
  branch-free, and measured 31 ns per value: about 190 instructions, most of
  them the compiler's guards around variable shifts. The writer that stayed
  takes the integer part as `⌊v⌋` (one conversion; the shortest decimal of
  a float below 2^53 crosses no integer the float does not, since any
  integer between them would be a float nearer the decimal) and the fraction
  as what remains of the digits, and stores each as a fixed-width word ending
  where it must end in a scratch buffer, the fraction first and the integer
  part and the point over its padding, then copies the scratch out in four
  whole words. A value's shape changes offsets, not code paths.
- **A coordinate is written in three words, none of them loaded back.**
  Since the canada round (see "The canada round" below) a value whose
  integer part has at most seven digits and whose fraction has 8 to 16,
  which is every full precision coordinate, goes to `appendFixedWords`:
  the integer digits with the point behind them, the first f−8 fraction
  digits behind the point, and the last eight at the end, each word stored
  straight into the output over the zero padding of the one before, in
  that order, so that the scratch and its four-word copy-out are gone.
  The integer part below 100 comes from a digit-pair table rather than a
  `digits8` word, and the variable shifts are masked so that the compiler
  drops its guards for a count of 64 or more. The writer alone was level
  (27.0 → 26.8 µs on `AppendFloatFull`, so the store-forwarding stall the
  scratch was suspected of was not the cost); the pair table and the
  masks took it to 24.8 µs, −8%.
- **Trailing zeros are counted, not divided out.** The search leaves them
  when the interval held a multiple of a hundred, and a short decimal is
  nothing but: 40.8 arrives as 4080000000000000. Dividing by ten in a loop
  cost 14 rounds on that value and put a short decimal at 34 ns; they are
  now the leading zero bytes of the fraction's last word (`LeadingZeros64`
  of a SWAR nonzero-byte mask) and simply left outside the length.
- **Short decimals never reach the search.** Without a short path the
  general writer put `small`'s encode up 9–15%. The path that was there
  before (candidate `round(v·10^f)` for f = 1…7, proven by one division)
  came back with two changes: a gate, one multiplication by 10^7 whose
  product is an integer for every decimal of at most seven places, so a
  full precision value pays two rounds instead of seven before declining
  (it sits after the one-place round rather than in front of it: in front,
  it cost every one-place decimal a round and read `small` +2–3% above its
  floor in the pooled measurement); and a writer that shifts the digits
  into one word a digit at a time and stores it whole, for the numbers of
  at most eight bytes that nearly all of them are. The same digits through two `digits8` words and a splice read
  15.6 ns per value against the old path's 12 on `small`'s three floats, and
  `small` +4%; the word-at-a-time loop reads 10.6 and `small` level.
- **The rounds are not a loop any more.** The canada round (below) found
  that the loop over the places was the formatter's one data-dependent
  branch pattern, and that a real file of coordinates is exactly the
  input that defeats it: three quarters of `canada.json` are within a
  few ulps of a six place decimal, pass the gate, and fail the proof at
  the fifth, sixth or seventh round, while one in ten is a short decimal
  after all. Where the loop exits is data, so the predictors miss once or
  twice per value: the gate cost 8 ns per value on the 1024 values of
  `AppendFloatFull`, which the predictors learn, and 15 ns on the 111k of
  `canada.json`. One and two places are still tried first, a round each,
  since they are what most short decimals have. After that there is one
  more round: the seven place candidate's trailing decimal zeros, four
  divisibility tests done at once (a multiplication by the inverse of the
  odd part, a rotation, a comparison taken as a borrow), say how many
  places the decimal has, and one division proves or refuses that
  candidate; the branch on the proof is the only one left whose outcome
  depends on the value. `BenchmarkAppendFloatCanada`, which reads the
  file from `ODJSON_BENCH_CORPUS`, exists for this: 34.5 → 31.9 ns per
  value, the two place value of `AppendFloatShort` 2 ns cheaper, the
  learned loop of `AppendFloatFull` +0.4 ns.
- **Parity is byte for byte.** `TestAppendFloatMatchesStrconv` runs 55
  million values against `strconv` (every decimal of up to six significant
  digits and seven places with its float neighbours, random bit patterns
  across the fixed range, binade edges, exact ties, the large integers),
  `TestFtoaPow10` recomputes the table with `math/big`, and
  `TestAppendFixedShapes` runs the writer on every digit count and point
  position against a byte loop.

## Float parsing

`strconv.ParseFloat` on a full precision coordinate measured 31 ns on the
7950X, and the decoder around it paid more than that: `ParseSimpleFloat`
read all seventeen digits before finding that they did not fit 2^53 and
declining, `numberLiteral` scanned the literal again to find its end, and
`strconv` scanned it a third time (`readFloat`, 29% of the `canada` decode
on its own) before fitting it. `odjsonrt/atof.go` does the three in one
pass and fits the digits itself, in 11 ns per coordinate:

- **The digits are read eight at a time.** After the point, each word of
  the fraction is tested for digits with one SWAR mask and, when it is all
  digits, folded into the mantissa with three multiplications (pairs,
  quads, the whole); the word that ends the fraction has its digits moved
  to the top and the rest filled with zeros, which fold to the value of the
  digits alone. A fraction of one digit, which most short decimals have,
  takes the byte loop instead: the word's three multiplications cost more
  than its one step. The integer part and the exponent stay byte loops;
  they are one to three digits.
- **The fit is Clinger's when it can be and Eisel-Lemire's otherwise.** A
  mantissa below 2^53 and a decimal exponent within ±22 are both exact
  floats, and one division or multiplication is correctly rounded, as
  before. Anything else is the algorithm of Lemire's "Number Parsing at a
  Gigabyte per Second" (2021), the one `strconv` itself runs after its
  scan: the mantissa normalised to 64 bits times a truncated 128-bit
  power of ten, whose high 54 bits are the result unless the truncation
  could have moved them, in which case the low word of the power is folded
  in. `pow10gen.go` writes that table too, 651 entries (q from −342 to
  308, the whole float64 range) in floor form next to the rounded-up
  entries the formatter's search multiplies by; the two are not
  interchangeable, since each algorithm's proof assumes its own rounding,
  and `TestAtofPow10` recomputes every entry with `math/big`.
- **What it declines, it declines rather than guesses.** A literal that
  lands exactly halfway between two floats as far as the product can tell,
  a subnormal, an overflow, more than nineteen digits, and every malformed
  spelling go to the general path, where `strconv` runs as before and is
  the only thing that produces an error. Every accepted literal is bit for
  bit `strconv.ParseFloat`'s: `atof_test.go` sweeps 200k random literals
  of one to nineteen digits with the point at every position and exponents
  across the range, the decimal expansions of the halfway points of random
  floats to 15–18 digits, every byte that can follow a literal (the word
  loads read past its end), and a canada-shaped ring in place.
- **The product is written out rather than called.** A call, even one
  never taken, gives `ParseSimpleFloat` a frame and a stack check that
  every float would pay; the first version, with `eiselLemire` as a
  function, read 5.5 ns on `40.8` against the old path's 4.4, and 5.8 on
  `1234` against 4.0. Inlining it by hand recovered a little (5.3 and 5.4),
  the rest is the exponent test and the wider fit, and the `small`
  fixture's three short floats are what it costs: see the round.
- **float32 keeps the old path.** Rounding the float64 result to 32 bits
  would round twice; a float32 literal that Clinger's division cannot
  settle exactly goes to `strconv`, as before.

## Measured and rejected, September 2026

A survey of what the fast JSON libraries do (sonic, simdjson, glaze,
yyjson, json-constantiater, the Go 1.27 `strconv`) produced eleven
candidates for the generated code and the runtime. Each was implemented
on its own branch and measured the same way: `bench/gen`, both
`encoding/json/v2` and `encoding/json` rows, every branch built four
times with `-ldflags=-randlayout=N` and the four layouts pooled over five
interleaved runs (n=20 per row), compared to `main` with `benchstat`. The
reason for the pooling is under "Measurement notes". What stayed:

| change | json/v2 rows that moved |
| --- | --- |
| the string stop test (`swarStringStop`, `swarUnsafe`) settles control bytes and quotes in one subtraction, by XORing each lane with 0x02 first | twitter encode -3.0% (and -2.5% under `encoding/json`); the decodes within 1.2% |
| `appendQuotedV2HTML` tests a word for all six escape bytes at once (`swarUnsafeHTML`) | `encoding/json` twitter encode -2.9%; the json/v2 rows, which never run that mode, within 0.6% |
| the generated encoder **opens the object with its first member's name** when no member is conditional, and **folds each string member's quotes into the literals around it** (`{"name":"` … `","next":`), the runtime writing the body alone (`AppendStringBodyChecked`) | small encode **-4.3%** (and -5.5% under `encoding/json`), twitter level; the decodes within 1.2%. Replicated on fresh builds (-4.0% / -5.2% in the first batch). A first cut put the ModeV2 body behind a separate switch function, which made every string two calls deep and read +1.9% on the twitter encode; the body now sits inside the switch function, and the quoted form is quotes written by the caller around the same call |
| a **small nested struct** (at most four members, none conditional, one level) is **spliced into its parent's encoder**, so its braces and quotes join the fusion above (`,"author":{"name":"` is one literal) | small encode **-2.5%** against the quote fusion alone (p=0.015 at n=48; -2.8% under `encoding/json`), twitter level. The call it removes is not the gain: three nested frames measured 0.7 ns, and splicing without the fusion read level |

What did not, with the numbers that decided it (json/v2 rows, p<0.05
unless marked ~):

| candidate | result |
| --- | --- |
| **a 256-bit filter in front of the strict unknown-name check**, so that a document full of unknown members does not pay the linear dedup scan | small decode **+8.1%**, `encoding/json` small **+3.6%**; twitter unmoved, because every `User` name is known and the unknown member's inner names already go through the skip filter. A first cut that kept the filter and the name slice in one struct escaped to the heap (allocations 6 → 11); the flat version still costs more on every object than it saves on the rare unknown-heavy one |
| **learned-order key speculation**: a per-type table remembers which member followed which, and the decoder tries that candidate before the byte switch | small decode **+10.3%**, twitter decode **+3.7%**, `encoding/json` small **+5.1%**. The atomic load and the compare cost more than the switch they were meant to skip, on documents already in declaration order; the shuffled-order case, where it could only gain, was not worth measuring after that |
| **an eight-digit SWAR fold in `ParseDecimal`** | every row ~ (small decode +2.6%, p=0.059). The numbers in both fixtures are short ids; the byte loop is already a handful of cycles |
| **decoding slice elements in place** (`append` a zero element, decode into `&s[len-1]`) instead of into a temporary that is then appended | every row ~. The element copy it removes is a few words per element |
| **opening the object with its first member's name** (`{"name":` as one literal, `}` unconditional) when no member is conditional, instead of writing a comma and patching it into a brace | `encoding/json` small encode -2.8% (p=0.015), json/v2 small -1.8% (p=0.068) in one batch, -4.0% / -3.2% in a second whose untouched v1 twitter decode moved -3.1% at the same time: not separable from layout on its own. Kept only as the base of the quote fusion above, whose literals it completes |
| **glaze-style front hash** for deep member-name trees (a hash of the first eight bytes selecting the candidate) | emitted nothing for the benchmark structs: the deep tree is exactly where the names share their first eight bytes (`profile_background_…`, `profile_sidebar_…`), so the hash cannot separate them. Structural, dropped before measuring |

Not attempted: length-specialised integer formatting for the narrow types
(`int8`, `int16`, `uint16`), which `strconv`'s two-digit tables already
handle in a couple of steps; json-constantiater's opt-in assumption tags;
anything that needs `GOEXPERIMENT=simd`.

### The decode round

A second pass, on the decoders alone, started from a profile of the
`json/v2` rows rather than from the literature: on `twitter` the whitespace
skip was 18% (12% in `skipSpaceSlow`, 6% in the inlined test), the strict
skip of the unknown `retweeted_status` members 30% for 42% of the bytes,
allocation 10%, and the string scan 19%; on `small`, 20% of the row is
outside the generated parser (the `json/v2` machinery, `sync.Pool` for the
string cache) and a further 11% is the six slice allocations the target
type needs. A check of the schema-known decoders in other languages
(System.Text.Json's source generator, DSL-JSON and fastjson2's name hashes,
Utf8Json's automata, glaze's compile time maps and its `minified`,
`null_terminated` and padding options, sonic-rs, Zig's `std.json`, the
Swift Foundation scanner, Jackson 2.18/2.19) and of the 2023–2026 papers
found nothing scalar that the generated decoder does not already do or that
the constraints allow: the remaining techniques either assume something
about the input (no whitespace, a terminator, padding the caller must
provide) or need SIMD. The same measurement procedure as above, every step
against the one before it.

What stayed:

| change | rows that moved |
| --- | --- |
| a **capacity hint per slice field** (`odjsonrt.CapHint`): the field's three decoders remember the largest length it has held and allocate the slice once at that size, coming down again when a decode finds the hint more than four times too large, bounded to 1 MiB per allocation; append growth and slices nested in elements are unchanged | `json/v2` twitter decode **-5.8%** (543 → 512 µs, p=0.000), B/op **-35%**: `Statuses` is 848 bytes, and growing a hundred of them from four copied 124 elements over five allocations. `encoding/json` twitter -1.6% (p=0.015); small and every marshal row within noise |
| the strict decoders' **unknown-name list as shared scratch** (`odjsonrt.UnknownNames`) instead of an `[8][]byte` zeroed on entry to every object, and the matched name no longer stored for an error path that can read it back. Every append is published through the cache (`AddUnknownName`), because a struct member nested after an unknown one takes its own start from the published length: a first cut that grew only the local slice let the nested object write over the outer one's names once the pooled cache was warm, and accepted a duplicate json/v2 rejects. `TestUnknownNamesSurviveNestedObjects` in `v2parity` decodes each case four times for that reason | `json/v2` small decode **-3.5%** and `encoding/json` small **-3.2%** (both p=0.000); twitter within noise. Frames: 416 → 192 bytes for the three-field `Author`, 464 → 224 for `User` |
| the **colon settled inline** after a raw name match (`odjsonrt.AfterName`, inline cost 47): the one space an indented document puts after it no longer reaches `skipSpaceSlow` through a call on every member | `json/v2` twitter -2.5% at p=0.14 on its own: not separable from layout. Kept with the change above, the pair reading twitter -3.3% against their base |

What did not:

| candidate | result |
| --- | --- |
| **indentation verified instead of scanned**: each object learns the newline-plus-spaces run of its first member and checks the rest against it with two masked word compares (`IndentAt`, inline cost 65), falling back to `SkipSpace` on a miss | twitter level (-0.2%), small **+3.0%** (p=0.003): the branch-free two-word path in `skipSpaceSlow` already costs about what the verification does, and the compact document pays for the extra code and three locals. Removed |
| **a wider duplicate-name filter** in `SkipValueStrict`, on the suspicion that 256 bits over forty-member objects scanned often | instrumented instead of built: on twitter the filter hits 346 times for 13,345 names (2.6%), 10,287 length compares in all, a few microseconds of a 510 µs decode. Nothing to widen |
| **choosing the string parser in the generated code** (`if strict { ParseStringStrict } else { ParseStringWith }`) instead of through `ParseStringV2`, a wrapper of two calls the inliner cannot take, so that every string costs one call less | `json/v2` twitter and small both -0.6%, while the marshal rows it cannot touch moved -2%: nothing above the floor. The wrapper's call is not where a string's time goes |

The round as a whole, against `main` in one interleaved run (four layouts
each, n=20): `json/v2` twitter decode **550 → 498 µs (-9.5%)**, small
**667 → 625 ns (-6.3%)**, `encoding/json` twitter -2.4% and small -2.7%,
all at p≤0.002, twitter's bytes per decode -35%. The floor of that run is
the `json/v2` small *encode*, which no decoder change can touch and which
read +3.7%: the generated file changed, and with it the alignment of every
literal after it, as described under "Measurement notes".

What is left on the decode side is what the profile said at the start:
allocation the target type dictates, the string scan, and a whitespace skip
that is already a handful of instructions per run. Each remaining candidate
is under the layout floor, which is why this round stopped here.

### The third decode round

The round after that started from the same profile and found the lever
the previous two had walked past: **bounds tests**. Every word loop in the
scanners read its word as `binary.LittleEndian.Uint64(data[i:])`, which
is two tests per word, the slice against the capacity and then, inside
`encoding/binary`, the sub-slice's length against eight, though the loop
bound had settled both; and every `p < len(data) && data[p]` kept a test
on the index, because the compiler cannot see that `p` is not negative.
The generated decoders had the same shape in every position test. Neither
is visible in a profile, which charges them to the line that carries
them. Each change was measured on its own against the one before it with
a micro-benchmark over the twitter document (`odjsonrt/scan_bench_test.go`:
the strict skip of the 73 `retweeted_status` values, the whitespace runs,
`scanStringStrict` over every string, `skipNonASCII` over every run), and
the stack as a whole with the pooled procedure below. What stayed, in
the order it was built:

| change | measured on its own |
| --- | --- |
| **long member names compared in sixteen byte pieces** (`internal/codegen`): the compiler expands a compare against a constant into word loads only up to sixteen bytes, and `User` has twenty names past that, each a call to `memequal` | the `User` decoder's `memequal` calls 34 → 16 |
| `true`, `false` and `null` as **one word compare** (`isTrue`, `isFalse`, `isNull`) instead of `hasLiteral`'s byte loop, which read 1.8% flat on twitter | — |
| the **colon after a parsed name settled inline** (`AfterName`) in `strictKey`, `ParseKey`, `ParseKeyStrict` and `scanKey`, where the one space after it reached `skipSpaceSlow` on every member | strict skip 124.4 → 122.9 µs |
| the any decoder's **duplicate check folded into the map insert**: whether the map grew says whether the name was new, so a member costs one map operation instead of a lookup at the name and an insert at the value; the frame keeps the name's offset for the error | — |
| **word loads through a sub-slice of exact extent** (`load64`, `load32`): one bounds test per word instead of two | strict skip 122.9 → 114.1 µs, whitespace runs 73.7 → 62.6 µs, `scanStringStrict` 121.3 → 110.3 µs |
| **indices tested against the length unsigned** (`uint(p) < uint(len(data))`) throughout the runtime, and the same emitted by the generator: one compare settles the test and the index | runtime bounds tests 120 → 80, `bench/gen`'s generated file 1106 → 514; whitespace runs 62.6 → 58.7 µs, `scanStringStrict` 110.3 → 108.3 |
| a **short plain string settled on its first word** (`shortString`): when the lowest lane the stop mask reports holds the closing quote, nothing the scan cares about stood before it, so a body of up to seven plain bytes costs no call. It takes the word rather than loading it, because with the load inside it costs 100 against the inliner's 80. A **member name of up to fifteen bytes settled on two words** (`shortName`) the same way: 26% of twitter's names end in the first word and 43% in the second | strict skip 113.2 → 108.0 µs, then 107.3 → 104.0 |
| `skipSpaceSlow` takes the **indent path first**, the space after a colon having lost every caller to `AfterName`, and tests the byte the run ended on with one compare before the table loop; the one-space test stays, after it, for the `", "` of a document written on one line, which a first cut dropped and which then cost +54% on that shape | whitespace runs that still reach it: indented twitter 44.8 → 38.5 µs, the same document rewritten with `", "` 21.6 → 23.1 |
| a **run of CJK text taken word by word** in `skipNonASCII`, without going back through the other scripts' patterns every six bytes | non-ASCII runs 19.1 → 16.5 µs |
| `EndUnknownNames` **skipped for an object that added no unknown name**, which is most of them | — |
| the **encoder's word loops and digit stores given the same treatment**: `load64` in `appendQuotedStream`, `appendStringBodyChecked` and `appendQuotedV2HTML`, sub-slices of exact extent under the float formatter's `PutUint64`, unsigned index tests in the byte loops; bounds tests in the encoder's files 106 → 89 | writing every twitter string once per mode: `ModeHTML` 383 → 326 µs (-14.9%, a byte loop with one test per byte gone), `ModeStream` and `ModeV2` -2%, `ModeV2HTML` level |
| **decoded strings carved out of shared chunks** (`StringCache.alloc`): a string the table does not hold is copied into the cache's current 4 KiB chunk instead of being allocated on its own, escaped strings are unescaped into a scratch buffer the cache keeps and carved from there, and a string longer than a quarter of a chunk keeps its own allocation. The trade, stated on `StringCache`, is retention: a string pins its chunk while reachable, and a pooled cache can pin up to 256 chunks through its table until the pool drops it. Approved as a product decision on 2026-09-12, having been declined before | two layouts, five interleaved runs, against the commit before: `json/v2` twitter decode **442 → 411 µs (-7.1%)**, allocations **2,468 → 1,037**, bytes -2.3%; `encoding/json` twitter -3.4%, small -1.4%; `json/v2` small level (p=0.075). A 16 KiB chunk read the same (-0.7%, p=0.075) and pins four times as much |

| the **any decoder's interface values assembled by hand** (`box.go`): the string and slice headers and the floats an `any` points to are carved from chunks of their own, and the interface is built from the type word of a real `any` and the slot's address, which is what the runtime's conversion does with a fresh allocation each. Checked at init against the conversions, and the `odjson_safe` tag selects those instead. Approved on 2026-09-12 with the chunks | two layouts, five interleaved runs, against the chunks alone: twitter's allocations per decode **1,037 → 475**, `json/v2` twitter decode level (-0.7%, p=0.25), bytes +0.5%; small, which has no `any`, +1.7% at p=0.04 and `encoding/json` twitter +2.6% at p=0.035, both the size of the layout floor. A tiny allocation costs about what the slot and the two words do; what the boxes remove is objects, not time, in a benchmark whose heap is otherwise empty |

| **`ModeHTML` and `ModePlain` scanned a word at a time** (`appendQuoted`): the v1 `MarshalJSON` modes were a byte loop over a table, with a remark that a word scan had once measured no faster; on `appendQuotedV2HTML`'s structure, with `swarUnsafe` or `swarUnsafeHTML` as the mask and encoding/json's U+FFFD for a byte that is not UTF-8, the same oracle tests against `json.Marshal` pass | writing every twitter string once: `ModeHTML` 352 → 229 µs (**-35%**), `ModePlain` 356 → 216 µs (-39%); `AppendStringKinds` ascii -44%, unicode -59%, mixed and escapes -16%, invalid level. In `bench/ab`, one process, n=15: the twitter encode **with odjson under sonic 309 → 273 µs (-11.6%)** and **under go-json 571 → 518 µs (-9.2%)**, both p=0.000; the small encodes level |

What did not:

| candidate | result |
| --- | --- |
| **selecting the byte a whitespace run ended on from the words already loaded**, branch-free, so the test that it starts a token does not wait on a load through the index and a table lookup | whitespace runs 73.7 → 82.4 µs (+11%): the variable shift and the select sit on the dependent chain, where the loads were overlapped by the core |
| **reading the scan words in place through `unsafe`**, which removes the one remaining test | the same as the sub-slice on every micro-benchmark; not kept, so the loads stay portable |
| `shortString` on the **string values the strict skip meets** | strict skip +1.4%: 45% of twitter's string values are longer than fifteen bytes, and those pay for the test |
| `skipStringStrict`'s body spelled into `SkipValueStrict`, one call less per skipped string | strict skip level |

The stack against `main`, pooled over four `-randlayout` builds a side and
five interleaved runs (n=20), in two separate batches: `json/v2` twitter
decode **490 → 447 µs (-8.8%)** after the first seven changes and
**491 → 432 µs (-12.0%)** with all of them, `json/v2` small decode
**634 → 608 ns (-4.2%)** and **631 → 602 ns (-4.7%)**, all at p=0.000.
The `encoding/json` decodes read -5.0% / -4.9% in the first batch and
level / -1.6% in the second, against a floor, from the marshal rows the
stack cannot touch, of +2.6% and -2.3%: the v1 rows sit inside it, the
json/v2 rows well above. The v1 rows are two thirds `encoding/json`'s own
validation pass, which hides what happens behind it: the generated
`UnmarshalJSON` called directly, base against stack over two layouts and
five interleaved runs, reads twitter **434 → 380 µs (-12.5%)** and small
**420 → 401 ns (-4.6%)**, both at p=0.000. On single builds, unpooled, the json/v2 twitter decode
went 474 → 418 µs and the small one 594 → 539 ns.

The whole branch against `main`, four layouts a side and five
interleaved runs (n=20), after the encoder change and the chunks:
`json/v2` twitter decode **499 → 411 µs (-17.6%)**, small **639 → 600 ns
(-6.1%)**, `encoding/json` twitter decode -6.1% and small -2.7% (p=0.057),
the twitter encodes -3.9% (`encoding/json`) and -4.3% (`json/v2`), all
others at p≤0.002; twitter's allocations per decode 2,468 → 1,037. The
small encodes read **+4.5%** in that run, which the encoder change does
not explain: measured on its own against the commit before it, three
layouts a side (n=15), it reads the small encodes +1.1% and +1.4% at
p=0.23 and p=0.15, and the twitter encodes -1.5% and -0.9%. What the
whole branch moves is the alignment of everything after the generated
decoders, which grew and shrank in every fixture; the small encode rows
are where that shows, as they did in the earlier rounds.

What is left is what was left before, minus the tests and the
allocations: the strict skip is 0.39 ns per byte skipped, the whitespace
skip 2.5 ns per indent run, and the 475 allocations a twitter decode now
makes are the maps, the `[]any` arrays and the struct slices the target
type dictates.

### The encode round

The rounds before this one were about the decode side. This one is the encode
side, and it is what moved the two marshal rows from level with sonic to
ahead of it. Against `main` at `4c33f05`, both trees built and run
interleaved, five pairs of `-count 2`: `json/v2` marshal `twitter` **−9.50%**
and `small` **−6.77%**, both at p=0.000, with every decode row of the same
pair inside the ±3% the layout floor moves them by. `encoding/json`'s marshal
rows moved −3.48% and −5.06% with them, since the number writer is shared.

**The string body writes as it scans.** Under `ModeV2`, the mode the direct
path writes, `appendStringBodyChecked` used to scan for the next byte needing
attention and then copy the run behind it with `append(dst, src[start:i]...)`,
which is a `runtime.memmove` call per string. The strings a document is made
of are short — twitter.json's 18,099 of them average 20.3 bytes — so that call
is a large part of what a string costs. It now takes room for the whole body
once, `len(src)-i+8`, a word of slack past the end, and stores each word it
loads before judging it: what lands above the first byte that needs attention
is either overwritten by the next store or left in the slack, because source
and destination advance together. Only an escape breaks that lockstep, and
only an escape takes the room again.

Three things were needed before the fusion paid. The first two were measured
on `BenchmarkAppendBodyTwitter`, added to `odjsonrt/scan_bench_test.go` for
this round: it writes every string of the twitter document through the entry
point generated code uses, and it is what any change to the string writer
should be measured with first.

- **The tail.** A string's last one to seven bytes were scanned a byte at a
  time, and a third of all strings are nothing but such a tail. Packing them
  into a masked word needs a shift by a value the compiler cannot bound, and
  Go guards those — the masked form measured *slower* than the byte loop it
  replaced, and the tail then cost as much as the word loop. What works is
  reading whole words that end where the string does: one word read backwards
  from the end for a string of eight bytes or more, whose lanes below the scan
  position can only be bytes already written out, and two overlapping halves
  for a string of four to seven. No shift at all. The micro-benchmark went
  178.6 → 158.7 µs.
- **One mask instead of two.** The scan stops at an escape or at a non-ASCII
  byte, which was `swarUnsafe(w) | w&swarHi`: two maskings, and an `&^ w`
  that clears exactly the high lanes the second term puts back.
  `(cq|e|w) & swarHi` is the same predicate in two operations rather than
  four: 158.7 → 152.0 µs.
- **One call per string.** With the `ModeV2` body behind a function of its
  own, a string cost two calls, the mode switch and the body. Writing the body
  out inside the switch is worth **1.92%** of the `twitter` encode and
  **2.33%** of the `small` one — the same mistake, and the same size, the
  September 2026 survey measured for a quotes-around-body wrapper.

**The non-ASCII run is copied where it is validated.** A quarter of
twitter.json's string bytes are not ASCII, in runs that average 56 bytes with
five of every six bytes in a run of thirty or more, and `skipNonASCII`
validated them without copying, so the encoder read them twice.
`copyNonASCII` is the same word cases with a store added to each; anything the
byte-at-a-time table settles it hands back to `skipNonASCII` and copies what
that validated, rather than carrying a second copy of the table. `twitter`
**−4.18%**, `small` **−1.77%**. What this round was not measured on, and
`bench/shapes` found on 2026-09-13 when the whole table was re-run against
the tree before it: a string that is dense non-ASCII from end to end pays
for the fused copy rather than gaining — `text-cyrillic` **+32%**,
`text-hangul` +19%, `text-cjk` +16%, `text-emoji` +9%, `text-latin` +6% on
the generated side (n=12, interleaved; the two merges after this round read
the same on those rows, so it is this round's), against `twitter` −16% and
`text-escaped` −15% in the same A/B. See "What the other shapes say", and
"The text round" below for what took it back.

**Integer digits go straight into the buffer.** `AppendInt` and `AppendUint`
were `strconv` wrappers, and `strconv` formats into a scratch array of its own
and copies the digits out of it — a call, a store-forwarding stall and a
`runtime.memmove` per number, which was a tenth of the `twitter` encode.
`digits8`, which the float writer already had, turns up to eight digits into
one word, and the digit count says how far to shift its leading zeros off, so
any integer is one to three stores into room taken once: `twitter` **−3.09%**.
Keeping `AppendInt` itself inside the inlining budget mattered as much as the
writer. With a call on each side of its sign branch it cost 133 units, so
every signed member paid two calls; taking the magnitude branch-free
(`(u^mask)-mask`) and passing the sign as a flag costs 78, and that alone is
`small` **−1.91%**.

**Rejected, with numbers:**

- **Unrolling the CJK loop.** Two words a turn (twelve bytes) read `twitter`
  +2.45% and `small` +1.19%. Three words a turn — twenty-four bytes, where
  three byte sequences and words line up again, so the stores do not overlap
  and eight characters are judged in one comparison — read +2.45% and +2.68%.
  The second result is the one that says why: `small`'s only non-ASCII string
  is 31 bytes and never reaches a twenty-four byte loop, so what it measures
  is the cost of the extra code in the function around it. `copyNonASCII` is
  the size it wants to be.
- **A sixteen byte scan in the fused body**, which the two-pass form had:
  level on the micro-benchmark. The same restructuring written with a `goto`
  back to the scan rather than a loop cost 2.3% on top of that — the loop form
  is what the register allocator wants.
- **Reaching `copyNonASCII` sooner**, by testing for a three byte lead ahead
  of the two byte and four byte cases: `small` +1.19% (p=0.06), `twitter`
  level.
- **A three byte case for the end of a non-ASCII run**, which would keep the
  last sequences of every run out of the table path: level on both rows.
- **A nil test inside `AppendAnyMode`**, to spare a call for each of the
  fourteen dynamic members twitter.json declares per status and per user and
  almost never fills: it puts the function at 82 to 104 inline units against a
  budget of 80, so it stops being inlined and the nil case costs a call again
  either way. It was redundant in any case — `internal/codegen` already emits
  `if v.Field == nil { … }` around the call, which is where that test belongs.
- **Writing integral floats and wide fixed integers with the new writer**
  rather than `strconv`: level on both rows (p=0.067 and p=0.245). Kept
  anyway, because it is what leaves the encode path with no `strconv` call in
  it at all.
- **The same fusion for `ModeV2HTML`**, the mode a direct-path `encoding/json`
  marshal writes. It was written — reservation, word stores, the backward-word
  tail, `copyNonASCII` for the runs, the line separators looked for after the
  copy and rewound to — and measured twice, four `-ldflags=-randlayout` seeds
  against four, five runs each (n=20). Both rounds agree on the `twitter` row:
  **−2.99%** (p=0.000) and **−2.86%** (p=0.004), and its untouched floor moved
  +2.0% and +0.6%, so the gain is that or a little more. The `small` row is
  where they disagree: **+2.83%** against an untouched floor of +3.47% in the
  first round, which is level or a shade better, and **+7.66%** (p=0.000)
  against a floor of +1.0% in the second. Level in one measurement and seven
  percent behind in the other is not a state a headline row may be left in. A
  profile puts about a fifth of the second figure inside the appender —
  `copyNonASCII` costs more than `skipNonASCII` plus the copy it replaces when
  a run's last bytes fall into the table path, which is exactly the shape of
  `small`'s one CJK member — and the rest outside it, spread. Two shapes for a
  string shorter than a word were tried inside it: two overlapping halves, as
  the `ModeV2` body uses (**+8.95%** on that row against a level floor,
  because this mode's word test carries five terms rather than two), and a
  byte loop storing as it goes (the +7.66% above). A large encode gaining 3 to
  5% is not worth a small one whose two measurements read level and −7.7%, so
  the mode keeps its two passes. What the attempt left behind is
  `odjsonrt/v2html_test.go`, which drives the appender against what
  `encoding/json` makes of the same literal through a `MarshalerTo` — the
  reformat this mode reproduces — over every prefix of a dozen shapes with one
  byte of each corrupted in turn. That oracle did not exist before and it
  covers the implementation that stayed.
- **Splicing `appendShortFloat` into `AppendFloat`**, the last place where a
  value cost two calls: level on every row pooled over four layouts (n=20),
  with the `encoding/json` `small` row trending −1.6% at p=0.057 and the
  `json/v2` one −0.7% at p=0.239. Not taken: it would cost
  `ftoa_short_test.go`'s pin on which values the short path accepts and
  declines, which is a performance contract nothing else records, and the
  measurement does not pay for it.

What is left, measured by replacing the `ModeV2` body with
`append(dst, src...)` — no scan, no validation, the wrong output and the right
timing — is **28.9 µs** of the `twitter` encode and **36.8 ns** of the `small`
one, against 35.7 µs and 40.8 ns measured the same way earlier in the round,
once the scan and the copy were already one pass. Roughly half of
the `twitter` figure is the non-ASCII validation. Of the rest of that row,
`bytes.Clone` — which `encoding/json/v2`'s `Marshal` makes of the buffer, and
which is not odjson's to remove — is 18%, and the dynamic members are 15%.

`ModeV2HTML`, the mode a direct-path `encoding/json` marshal writes, still
scans and copies in two passes — not for want of trying; see the rejected
list above. Its row moved only by the number writer.

### The second encode round

A round on top of the first one, on `main` at `8a12738`, asked to take the
encode side as far as it goes. What it found is mostly where the floor is.
Every figure is the pooled procedure of the Measurement notes: four
`-ldflags=-randlayout` seeds a side, five interleaved runs, n=20 per row,
the decode rows read as the untouched floor, and a touched row counted only
at p<0.05 and above that floor.

**Where the `twitter` encode goes**, from a profile of the `json/v2` row on
the tree the first round left: the generated encoders and everything they
call are about 70% of the row's wall time; `bytes.Clone`, which
`encoding/json/v2`'s `Marshal` makes of the buffer, and the large allocation
behind it are about 16%; the rest is the encoder pool and the collector's
share of a benchmark that allocates 262 KB per call. Of odjson's part, the
string writer is about 60% (17 µs of it the non-ASCII runs, whose six byte
CJK loop is ALU bound at a little over a cycle a byte), the dynamic members
about a quarter — half of that Go's map iterator over the `[]any` of
`map[string]any` the URL entities decode to, which has no faster public
form, the rest the strings inside those maps — and the integers about a
seventh. The 4,754 value strings hold 200 KB,
an average of 42 bytes, so the string writer's cost is its bytes rather than
its calls: 38% of the strings are under eight bytes and take no loop at all.

**Kept: two-shaped members fold into the literals around them.** A bool, a
nil-able pointer, slice, map, `[]byte` or interface member is written by a
branch, and the literal the encoder carries forward (`pending` in
`encodeStruct`) had to be flushed ahead of it: two appends where one would
do. Such a member is now held back with the text before it and flushed as an
if/else whose arms each write that text, their own shape, and the text that
came due after them, up to the next member's name — `true,"hots":` and
`false,"hots":` for a bool, `[]` or `null` with the mode test for a nil
slice, the opening bracket joined to the name for a non-nil one. The map
key's closing quote and colon join its value the same way, and a struct with
any unconditional member patches its opening brace statically.
`Marshal/encoding-json/small` **−3.85%** (p=0.000); every other marshal row
and every decode row level (`json/v2` `twitter` +0.8% at p=0.095). The
twitter document's 2,791 bools and 1,946 nulls each save an append, but the
arms carry the literals twice and the wide encoders grow by about a quarter
(`Statuses` 7.4 → 9.3 KB of machine code, `User` 9.1 → 11.3 KB; `Book`, with
few such members, by a tenth), and on that row the two cancel.

**Rejected, with numbers:**

- **Testing `ModeV2` first in `appendStringBodyChecked`**, one comparison
  instead of the three a `switch` over the other modes made ahead of it, and
  the `len(src) == 0` test dropped. `BenchmarkAppendBodyTwitter` `v2`
  **−4.55%** — and `v2html` **+5.67%**, though that mode's appender did not
  change (its assembly is byte for byte the same) and the hand-off to it got
  a comparison shorter. Pooled: `json/v2` `twitter` **−2.07%** (p=0.018),
  `encoding/json` `twitter` **+2.04%** (p=0.004), both `small` rows level.
  Four forms of the test (the mode the direct path writes first; `ModeV2HTML`
  first; a five-way `switch` with `ModeV2` explicit; the first form with the
  length test kept) all read the same way on the micro-benchmark, the
  `v2html` loss tracking the size of the change rather than its shape: the
  function shrank by exactly 32 bytes, which is the alignment the linker
  gives a function, and a row whose work is all in a callee moved four
  percent on that alone. Not something a source change controls, so not
  taken; a gain on the primary row bought with the same loss on the
  `encoding/json` one is not a gain.
- **`ModeV2HTML` as one pass**, written a second time: the `ModeV2` body's
  structure (room taken up front, every word stored before it is judged, the
  backward word for the tail), a six-term `swarUnsafeHTMLOrHigh` mask, and
  — to stay clear of what sank the first attempt — the byte loop for a
  string shorter than a word and `skipNonASCII` plus `copyRun` for the
  non-ASCII runs rather than `copyNonASCII`. `BenchmarkAppendBodyTwitter`
  `v2html` **−7.59%** (p=0.002), `v2` −3.18% from the shared prologue. On the
  rows, with the mode test above: every marshal row level (n=20, `encoding/json`
  `twitter` p=0.989); without it, stacked on the fusion alone: level again
  (`encoding/json` `twitter` **−0.2%**, p=0.529; `small` +1.3%, p=0.129). A
  profile of the `encoding/json` `twitter` row shows the appender's share
  fall by a tenth and the difference reappear inside `appendAny`, whose code
  did not change. Not taken: `v2html_test.go`'s oracle passes on it, but
  twice level on the row it exists for is not a state to ship more code in.

**What the floor is.** On the `json/v2` `twitter` row, 30% of the wall time
is `encoding/json/v2`'s own — the clone and the collector — and of odjson's
70%, half is the string writer at about a cycle a byte with a scalar word
scan and a branch-predicted loop exit per string, a quarter is the dynamic
members with the map iterator half of it, and the generated code's own
literals and tests are about 7%. The
`small` row is 277 ns of which 105 ns are odjson's, three strings, five
numbers and eleven member names. Two changes that each moved their
micro-benchmark by four to eight percent moved neither row past the layout
floor. Anything further here is either json/v2's, the runtime's, or SIMD.

### The fourth decode round

A round on top of the third, on `main` at `49531dd` (after the two encode
rounds), asked to take the decode side as far as it goes. Every figure is
the pooled procedure of the Measurement notes: four `-ldflags=-randlayout`
seeds a side, five interleaved runs, n=20 per row, the marshal rows read as
the untouched floor, and a touched row counted only at p<0.05 and above
that floor. The micro-benchmarks are `odjsonrt/scan_bench_test.go`'s,
pooled the same way; `BenchmarkParseStringTwitter`, every string of the
document through `ParseStringStrict` with a pooled cache, was added for it.

**Where the `twitter` decode goes**, from a profile of the `json/v2` row on
the tree the third round left (415 µs): the strict skip of the 73
`retweeted_status` values is 32% of the wall time, of which `strictKey`
(the member names with their duplicate filter) is 12% and the rest the
string scan and the whitespace; `User`'s decoder and what it calls is 29%;
`scanStringStrict` is 16% and `skipSpaceSlow` 8% of the whole; the string
table 6%; the zeroing of the chunks and the `Statuses` array 3%; the
collector about 8% of a benchmark that allocates 247 KB per call (92 KB of
chunks, 88 KB of `Statuses`, 40 KB of `any` maps and arrays, which are 312
of the 475 objects). The document's 18,099 strings hold 369 KB, 58% of its
bytes, at a mean of 20 bytes, 64% of them sixteen bytes or fewer; the
whitespace is 168 KB in 15,481 runs. The `small` row is 600 ns, of which
about 90 ns is the harness (`encoding/json/v2`'s decoder pool and
arshaler), about 100 ns the five slice allocations the type dictates, and
the rest the eleven members and four nested objects.

**Kept: the indent before a member settled without a call.** The
generated decoders emit, at the top of the member loop and of every array
element, SkipSpace's own inline test and behind it
`SkipSpace(data, SkipIndent(data, p))`: `SkipIndent` consumes the newline
and the run of up to sixteen spaces the way `skipSpaceSlow` does and
returns p for anything else, at exactly the inliner's budget, so the test
on the byte it stops at is SkipSpace's; `SkipValueStrict`'s separator loop
does the same. A document with no whitespace pays what it paid. `json/v2`
`twitter` decode **404.8 → 397.3 µs (−1.85%**, p=0.002), `encoding/json`
`twitter` decode **−2.2%** (p=0.021), both `small` rows and all four
marshal rows level; the strict skip micro-benchmark 103.6 → 101.5 µs
(−2.0%). A first form put SkipIndent ahead of SkipSpace's test at every
site: `json/v2` `twitter` −2.17%, but `json/v2` `small` **+4.0%** (p=0.000)
in a run whose untouched `encoding/json` `small` encode read +7.4%, so the
guard was added and the pair re-measured on four fresh seeds; that is the
figure above. This is not the rejected experiment of the first round,
which forced skipSpaceSlow's whole body into every one of the 249 sites.

**Rejected, with numbers:**

- **`strictKey` with `shortName` spelled into it and the filter hash
  taken from the two words the scan loaded** (`oneWordNameHash`,
  `twoWordNameHash`, held to `nameHash` by a test), which removes the
  `shortName` call and `nameHash`'s two loads from every name the strict
  skip meets. Strict skip **106.3 → 109.9 µs (+3.4%**, n=20 pooled); with
  the scan spelled in and the hash still taken from the bytes, +2.6% on a
  single layout. Fewer calls, and slower: the two inlined `shortString`
  bodies in a function that already holds the names list, the level and
  the document cost more in register pressure than the leaf call did.
- **`slot` under the inliner's budget** (cost 99 → 74: the two words read
  in place through `unsafe` on the architectures with an unaligned load,
  an `encoding/binary` spelling elsewhere and under `odjson_safe`, strings
  under four bytes left to the chunk allocator), so that `Make`,
  `MakeValid` and `MakeUTF8` pay no call for the hash. Every string of the
  document through `ParseStringStrict`: **308.6 → 306.0 µs (−0.85%)**,
  0.14 ns a string; the rows level. The call is not where a string's cost
  is — the table load and `memequal` are — and two arch-gated files are
  not worth 0.14 ns.
- **Slices of scalars carved from the string chunks** (`CarveFor`,
  `Carve`, `CarveEnd`: the room reserved off the chunk up front, the
  elements appended into it, the capacity clamped to the length at the end
  and the unused room given back when nothing carved behind it; `[]int`,
  `[]float64` and `[]bool` fields, the pointer-free kinds the decoder
  parses inline). `small`'s allocations 6 → 3 and 487 → 458 B — and
  `json/v2` `small` **+2.8% and +3.5%** on two independent sets of four
  layouts (p=0.000 and 0.001), `encoding/json` `small` +4.7% and +4.3%,
  `encoding/json` `twitter` +5.6% and +3.3%, `json/v2` `twitter` level. A
  noscan allocation of sixteen or thirty-two bytes is a bump of the tiny
  allocator or a size-class free list, about what the two generic calls
  and the reservation bookkeeping cost, so removing three of them buys
  nothing and the code in the loop costs the rest. The string chunks pay
  because a string was an allocation plus a copy plus a collector object
  for each of thousands; a slice field is one per field.

**Not levers, by these numbers.** Assembly or SIMD for the string scan: a
Go assembly call costs more than one SWAR word, and 64% of the strings end
inside two. Zeroing the chunks through a `runtime.mallocgc` linkname: about
1% for a runtime dependency the direct path's gate does not cover. The
harness share of `small`: json/v2's. What is left is what the third round
left, minus one call per member: the strict skip at about 0.38 ns a byte,
the string scan at about a cycle a byte with a call per string longer than
a word, the whitespace at 2.5 ns a run, the 475 objects the target type
dictates, and the collector's share of them.

### The canada round

A round on `main` at `e64880c` (after the re-measure of 2026-09-13), asked
to take `canada.json` as far as it goes. A census of the file first: 2.25 MB,
111,126 numbers, 90% of them seventeen significant digits with fifteen
fraction places, none with an exponent, 46 integers; 55,563 two-element
`[]float64` points in 480 rings. The gen rows read 4.45 ms to encode
(1.17× against reflection) and 8.16 ms to decode on `json/v2` (1.32×),
11.7 ms on `encoding/json` (1.09×). Three commits, in the order they were
measured, each `-count 6` on `bench/shapes` against the base binary, since
the moves are far above layout noise; the untouched rows were then read
with the pooled procedure of the Measurement notes.

**The decode profile said every literal was scanned three times** (see
"Float parsing"): `strconv.readFloat` 29%, `ParseSimpleFloat` declining
23%, `numberLiteral` 7%, the fit itself 12%. The one-pass parser with the
Eisel-Lemire step took the `json/v2` decode from 8.16 to 2.68 ms (−67%)
and `encoding/json`'s from 11.7 to 6.2 ms (−47%); `floats` −48% / −27%,
`numbers` −38% / −21%, `twitter` and `dense` level. sonic's and go-json's
gen rows moved the same way (−58% and −55%) and still trail those
libraries' own decoders (4.0 ms against sonic's 3.4), which is the
skip-and-validate floor of "The two third-party libraries", unchanged.

**The encode profile was the formatter**: `AppendFloat` 88% of the row,
of which `appendFixed` 33% (its `digits8` calls 17%), the short-decimal
gate 30% flat (`appendShortFloat`, the one-place round and the 10^7 gate a
coordinate pays before it is turned away), the search 12%. The
three-word writer of "Float formatting" is what was kept first: −8% on
the formatter, `canada` −3.3% and `floats` −4.2% on both libraries,
`numbers` −1.3%.

**Then the formatter was measured on the file rather than on a loop.**
`AppendFloatFull`'s 1024 values read 24 ns each; the same code on
`canada.json`'s 111k values read 34.5, and the gap closed as the loop
shrank (28.5 ns on 512 of them, 30.5 on 1024, 34 on 8192 and beyond),
which is the branch predictors running out of history. Timing the stages
apart on both streams put the whole of it in `appendShortFloat`, 8 → 15
ns, and a count of its outcomes said why: 81,816 of the 111,126 values
pass the 10^7 gate, because a coordinate produced by arithmetic is a few
ulps off a six place decimal, 73,818 of them then fail the proof at the
sixth round, 7,245 at the fifth, and 11,840 are short decimals accepted at
various rounds. Where the loop exits is data. The single round of "Float
formatting" replaces it: `canada` −11% against `main` on both libraries
(4.54 → 4.04 ms in that batch), `floats` −6.4%, `dense`, whose floats
have two places, −6.7% from the two place round, `numbers` −3 to −4%,
`twitter` level. The three-word writer and the single round together are
what the encode column of the shapes table shows. The marshal rows of the
README's two payloads, pooled again for the single round on their own
(four fresh seeds a side, five runs, n=20): `json/v2` `twitter` and
`small` level (p=0.95 and 0.13), `encoding/json` `twitter` +1.4% (p=0.02)
and `small` level (p=0.12, ±6%); the three one place floats of `small`
and the one of `twitter` take the same first round as before.

**Then the allocations were a third of what was left**: 57,634 per decode,
55k of them the points, and `mallocgc`, `makeslice`, `growslice` and the
collector's share read 15–20% of the profile after the parser. The scalar
slab (see `odjsonrt/slab.go`) took the `json/v2` decode from 2.68 to
2.44 ms (−9%) and `encoding/json`'s from 6.2 to 5.98 (−3.5%), the
allocations to 2,289 and the bytes from 6.35 to 5.51 MiB; `floats` reads
24,002 → 1,052 allocations. The fourth decode round turned this idea down
(see its list below) when it carved the scalar *fields* of a struct:
`small`'s three field slices are three tiny allocations, a bump of the
allocator each, and the carving cost more than it saved. This round
carves only a scalar slice that is not a struct field, the element of a
slice or map, where the count is in the thousands and a field's capacity
hint is not there to help; a field keeps its hint and its own allocation,
and `small`'s rows are not on the path.

**Against reflection, after the three:** `canada` reads 1.28× / 4.52× / 1.28× / 2.13× (v2 Marshal / v2 Unmarshal / v1 Marshal / v1 Unmarshal, against 1.16× / 1.32× / 1.16× / 1.09× in the table above; the encode ratios are the single round's, the decode ratios were measured before it), `floats` 1.57× / 4.15× / 1.57× / 1.91× (from 1.50× / 2.02× / 1.53× / 1.35×) and `numbers` 1.52× / 1.87× / 1.52× / 1.15× (from 1.37× / 1.21× / 1.34× / 0.91×); `numbers` on `encoding/json` decode, one of the two rows that was below 1×, is above it now, since that path's `odjsonParse` runs the same parser. The absolute `json/v2` `canada` rows are 4.04 ms to encode and 2.42 ms to decode against reflection's 5.19 and 10.94; the table rows above are updated to these.

**The untouched rows**, pooled (four `-randlayout` seeds a side, five
interleaved runs, n=20): the `json/v2` decodes are level (`twitter` 390.6 → 389.6 µs, p=0.31; `small` 597 → 603 ns, p=0.10), the `encoding/json` decodes read `twitter` +3.0% (p=0.006) and `small` +2.6% (p=0.000), and the four marshal rows, which nothing on the branch touches (their floats are short decimals, on the path that did not change), read `twitter` level and `small` −6.0% / −7.1% at p≈0.035 with ±3–4% spreads: the batch's layout floor is at least that wide, and the two `encoding/json` decode moves sit inside it, as the same row's −5.2% did under an encoder-only branch in the survey. What the branch demonstrably costs those rows is the wider parser on their three and one short floats: 0.9 ns each in the micro-benchmark, under 0.3% of either row.

**Not taken, with numbers:**

- `eiselLemire` as its own function, the natural shape, costs every float
  a frame and a stack check: 5.5 ns on `40.8` against the old 4.4, 5.8 ns
  on `1234` against 4.0; hand-inlined it reads 5.3 and 5.4, and the
  remaining half nanosecond is the exponent test and the wider fit.
- The three-word writer on its own was level (27.0 → 26.8 µs on the 1024
  coordinates): the scratch's store-forwarding stalls, named as the next
  lever after the formatter round, were not a cost the hardware charged.
  The digit-pair table for integer parts below 100 and the masked shifts
  are the −8%.
- Three branch-free rewrites tried on the same stream while hunting the
  mispredicts, before the stages were timed apart: `numDigits` deciding
  its correction by the sign of a difference and the integer part of up
  to three digits assembled without a branch on its size read +3%
  together on the stream and +6% on the learned loop, since those
  branches are well predicted and the arithmetic is not free; the two
  selects of the shortest search made branch-free, with the nearest
  integer always computed, read −2% on the stream and +9% on the learned
  loop, the cost of the multiplication it no longer skips. Neither kept.
- The single round without its nearness early-out, every value paying
  the divisibility tests and the division, read −4% on the stream and
  +30% on `AppendFloatFull`'s random full precision values, which never
  pass the gate; the early-out costs `canada` a mispredict on one value
  in four and is kept for the files that are not coordinates.
- The generated code still calls `ParseSimpleFloat` and, when it
  declines, `ParseFloat`, which runs the fast path a second time before
  `strconv`. After this round a decline is a halfway case, a subnormal or
  twenty digits, rare enough that splitting a slow entry point out was not
  worth a second exported function.

### The text round

A round on `main` at `088a337` (after the re-measure of 2026-09-13), asked
to take back what the encode round had cost the five `text-*` encode rows
whose strings are non-ASCII from end to end. Where those rows spent their
time first, with a micro-benchmark shaped like them
(`BenchmarkAppendBodyText` in `odjsonrt/scan_bench_test.go`: 96 lines of
at least 80 bytes of one script's words, the corpora `bench/shapes` builds,
through `AppendStringBodyChecked` under `ModeV2`): a line of Cyrillic ran
at 1.25 GB/s, four cycles a byte. Its letters are two bytes and its spaces
one, so `copyNonASCII`'s four-sequence word case took one word of each
word of text and then the two letters before the space failed all four
word tests, fell to `skipNonASCII` — which ran the same four tests again
before its table — and came back through `copyRun`: two calls and some
fourteen failed word tests per fifteen bytes. Hangul was worse for another
reason: `cjkWord` refuses the lead ED, whose second byte is restricted, so
every syllable above U+D000 sent the rest of its run to the table. Japanese
and Korean words of two to five characters between spaces paid a call and a
return to the ASCII scan per word. What the round did:

- **Two byte text is taken a word at a time, at a fixed stride.** The
  `ModeV2` body's two byte branch is now a loop over `swarTwoByte`, which
  judges a word by three exact lane masks — leads (`11xxxxxx`),
  continuations (`10xxxxxx`), and leads below C2 — and one comparison,
  `cont == lead<<8 | carry`: every continuation follows a lead, every lead
  but the top lane's is followed by one, and `carry` says whether the
  previous word ended in a lead that this word's first byte must
  continue. That is what `swarLatin` could not do — it refused a lead in
  the top lane, and Cyrillic puts a sequence across every other word
  boundary, which is why putting it in the scan loop had lost on Cyrillic
  before. The loop advances eight bytes whatever the word held; a first
  version advanced seven when the top lane was a lead, and read 4.3 µs on
  the Cyrillic micro against 3.1 µs at the fixed stride, because a stride
  that depends on the word's contents puts the next load behind the
  judgement of the previous one. When the loop stops with a lead owed it
  steps back onto it, its store standing, and the byte loop for the last
  seven bytes judges the pair. The helper returns the lead mask and a
  "bad" word rather than a verdict, at a cost of 59, so that it inlines;
  as one function with the escape test folded in it cost 100 and was not
  inlined, and cost 4.3 µs against 3.1 µs. Cyrillic **6.65 → 3.09 µs**
  (−54%), Latin **4.53 → 3.05 µs** (−33%) on the micro, against 4.68 and
  4.29 µs on `4777ed8`.
- **`copyNonASCII` takes the words between runs of three byte text.**
  Its `cjkWord` loop is as it was, six bytes a turn, and where it stops the
  word is judged by `swarMixed` and `swarMixedRange` — a lane classifier
  for two and three byte sequences among ASCII, the same carried-lead
  idea with a carry of one or two lanes, E0 and ED tested by bit 5 of the
  second byte as `cjkWord` tests them and refused in the top lane where
  that byte is out of reach, the escape test `swarUnsafe`'s — and the next
  word goes back to the `cjkWord` loop when it starts on a three byte
  lead, or on through the same test when it does not; the first word with
  no non-ASCII byte in it returns to the caller's scan. Split in two so
  that each half inlines (68 and 56 against the budget of 80): as one
  function of cost 160, called per word, the Japanese micro read 5.9 µs
  against 5.0. CJK **5.73 → 4.91 µs** (−14%), Hangul **7.37 → 5.42 µs**
  (−27%) on the micro, against 4.96 and 6.10 µs on `4777ed8`.
- **The last sequences of a string come from four byte loads.** Most of
  `twitter.json`'s runs end at the end of the string, in the seven bytes
  the word loops cannot reach, and those went to the table and `copyRun`
  one byte at a time; `cjkSeq`, the `cjkWord` test with the upper lanes
  filled in, settles up to two of them from a `load32` first.
- **The lone four byte sequence is judged from one load.** The hit path's
  test for an emoji among ASCII was three indexed continuation checks; it
  is one masked compare on a `load32` now, emoji **3.83 → 3.66 µs** on the
  micro.

**What the rows say.** Three-way `bench/shapes` A/B, `4777ed8` against
`main` against this tree, interleaved, two rounds of `-count 6` (n = 12),
`json/v2` encode, generated side: against `main`, `text-cyrillic`
**−45.8%**, `text-latin` **−30.3%**, `text-hangul` **−21.9%**, `text-cjk`
**−13.2%**, `text-emoji` −1.2%, `text-escaped` −0.9%, `unique-strings`
+0.5%, `text-ascii` +1.1%; against `4777ed8`, −27.7%, −24.8%, −7.8%,
+0.5% and +4.7%. The reflection side read within ±1% on every row, and the
`encoding/json` column, whose appender was not touched, moved −0.9% to
+3.5% — the layout of a binary whose `copyNonASCII` grew, since the
`skipNonASCII` those rows call is byte for byte what it was. The pooled
`bench/gen` A/B (four `-randlayout` seeds a side, five runs, n = 20):
`json/v2` `twitter` **+0.2%** (p = 0.55), `small` +0.9% (p = 0.43),
`encoding/json` −0.5% (p = 0.18) and −1.5% (p = 0.48) — level, all four.
The single-layout shapes binary read `twitter` +2.2% and `twitter-compact`
+2.8% on `json/v2` in the same A/B, which is what a single layout does
(see "The second encode round"); the pooled figure is the one to trust.

**Rejected, with numbers:**

- **Widening `cjkWord` to E0 and ED in the hot loop.** The second-byte
  test costs five operations in the six byte loop `twitter.json` spends
  its string time in: Japanese micro **+15%**, `twitter` micro +5%, and
  Hangul only −4.5%, because a word of Korean between two spaces is still
  a call per word. The test lives in `swarMixedRange` instead, where a
  word that has already left the loop pays it.
- **Staying in the mixed loop once entered.** The first form judged every
  word after the `cjkWord` loop by `swarMixed` until a word with no
  non-ASCII byte came: `twitter` micro **+9.7%** across four layouts.
  Tweets put a digit or a bracket between two stretches of Japanese every
  few dozen bytes, and from then on a dense run cost sixty operations a
  word instead of eight per six bytes. The loop returns to `cjkWord`
  whenever a word starts on a three byte lead, and the mixed test is
  gated on the word's first byte, so a word of pure Japanese never pays
  it.
- **Carrying the loaded word around the outer loop.** With `w` loaded at
  the bottom of the loop and judged at the top, the `cjkWord` loop grew
  four register moves a turn over `skipNonASCII`'s: `twitter` micro
  +2.5%. Loaded inside the loop, as `skipNonASCII` does, and again after
  it, the moves are gone.
- **The escape test after the structure tests.** A run of `twitter.json`
  that ends on a line break went through `swarMixed` and
  `swarMixedRange` before `swarUnsafe` reported the `\n`; with
  `swarUnsafe` first the `twitter` micro came from +2.5% to +1.5%, and
  the four byte loads for the string's last sequences to +1.4% (p =
  0.065), which is the residue the pooled rows cannot see.

What is left on these rows: the emoji row's remaining 5% against
`4777ed8` is the word store an emoji among ASCII pays in the fused scan,
the design that won `twitter` its 16%; `swarMixed` refuses four byte
sequences, so a document of dense emoji still goes through the table;
and the mixed loop costs some sixty operations a word where the two byte
loop costs twenty, because it classifies three sequence lengths at once.

### The fifth decode round

A round on `chore/go-json-v0.11.1` at `ad0861e`, after the re-measure that
found go-json v0.11.1 level with odjson on decode (branch
`perf/decode-round5`). The question was what go-json's rewrite does that
odjson does not, and where odjson loses to it by shape. Read from its
source: the input is copied with a nul byte after it, so every scan runs
without a bounds test; the values of an unknown member are skipped by a
goto state machine that calls nothing (`skipFast`), and a whole compound
value by 64 byte masks of quotes and brackets with a prefix-xor for the
string state, AVX2 on amd64 and words elsewhere; strings and keys are
found by `keyEndBytes`, a word scan like `swarStringStop`; numbers are
parsed in one pass to nineteen digits; strings go to an arena and their
interface headers to slabs, as odjson's do; an object decoded into an
`any` pushes its members to a stack and makes its map once, sized. Most
of that odjson already had. What it did not, by the profiles of the rows
it lost — `int-large` 0.38×, `float32` 0.46×, `skip` 0.56×, `text-escaped`
0.63×, `generic` 0.66×, `numbers` 0.71× — is below, in the order it was
taken. Pure Go throughout, as before: no assembly.

Every figure is a `bench/shapes` json/v2 decode row, the branch's binary
against the previous commit's, interleaved, `n=6` on one layout unless it
says *pooled*, which is four `-randlayout` seeds a side, `n=8`. The
README's three rows (`bench/gen`, pooled, n=8) are level on every one of
them: the round is about the shapes, not the payloads that were already
ahead.

**Kept:**

- **Integers to the width of the type.** `ParseDecimal` declined at more
  than eighteen digits, where the value could exceed an `int64`, and
  `strconv` took every nineteen digit literal (see "The nineteenth digit
  is a cliff"). Nineteen digits cannot overflow the `uint64` accumulator,
  so the one range test at the end is all it costs to take them; the new
  `ParseUnsigned` takes the twentieth digit a `uint64` has room for with a
  check on that digit alone, and the generated decoders use it for
  unsigned fields, where the sign test goes away. `int-large` **−73%**,
  `uint-large` **−71%**, `int-18` −5.6%, `int-small` −2.3%.
- **float32 in one pass.** The Eisel-Lemire product cut at 25 bits, with
  the float64 arm's declines, after the exact float32 operation, which now
  takes an exponent too. `float32` **−60%**, `numbers` **−54%** (its
  `int64`, `uint64` and `float32` slices together), `float-short` level.
  `TestParseSimpleFloatRandom` holds every accepted float32 literal to
  `strconv`'s bits, on the float64 sweep and on a sweep of the literals a
  float32 field sees, and `TestParseDecimalWidth` pins the widths.
- **A skipped scalar without the compound skip's stack.**
  `SkipValueStrict` declared the name list and the per-object filters of
  its duplicate check on entry, whatever the value: two kilobytes zeroed to
  skip a string. The scalars are settled first with nothing declared, and
  only an object or array reaches `skipCompoundStrict`. `skip` **−16%**,
  `map-items` −3.2%, `twitter` −1.9%.
- **Unescaping in the pass that validates.** `ParseStringStrict` scanned a
  literal with escapes to its end, then `unquoteAppend` walked the body
  again, finding every backslash a second time with an `IndexByte` call
  per run and decoding `\u` a byte at a time. The scan's loop is unchanged
  for the strings without an escape, which are most; the first backslash
  hands over to `unescapeStrictFrom`, which copies the prefix into the
  cache's scratch and from there appends each run and each decoded escape
  as it passes them, with a table for the hex digits. `text-escaped`
  **−54%** pooled (25.4 → 11.7 µs, against go-json's 15.9), `text-ascii`
  +2%, the other text rows level. A first form carried the copying loop's
  state through the loop every string runs, and the strings without an
  escape paid for it — `text-ascii` +7%, `text-latin` +6%,
  `unique-strings` +3% pooled — which is why the two loops are two
  functions.
- **An object's map made once, sized, in `parseAny`.** The members go to a
  stack of entries the cache keeps, and the map is made when the object
  closes, with room for all of them; the duplicate check moves to that
  insert, where it costs what it did. `generic` **−7.3%**, `sparse` −2.5%.
- **The any boxes' chunks, per document.** The profile of `generic` was 30%
  collector against go-json's 20% at the same bytes per call, and
  `GODEBUG=gctrace=1` said why: a live heap of 24 MB against 15, with
  13 MB of it `parseAny`'s output by the in-use profile — output that
  should have been garbage. The header chunks of box.go were the cache's,
  carried from one document to the next, and a chunk stays alive while
  any one box in it does; a box points at a value whose elements point at
  boxes in the chunk before, so a pooled cache held every document it had
  ever decoded, through a chain of chunks, and the collector scanned all
  of them on every cycle. `PutStringCache` now drops the chunks, and a
  document starts with chunks of sixteen headers that double up to the
  full size. Live heap 14 MB; `generic` **−4.3%**, `small` −3.9%,
  `map-items` −2.1%, `twitter` and `page-3k` level. This was a memory
  leak by any name, in every pooled decode of a type with an `any` in it;
  the speed is the smaller half of the fix.
- **A filter over an object's unknown names.** The strict decoders
  compared every unknown member name against every earlier one in the
  object, k²/2 string compares for k unknown members. `UnknownName` keeps a
  64 bit filter per object, one word the object zeroes, and scans the list
  only on a hit. `skip` **−7.1%** pooled, `twitter`, `small` and `page-3k`
  level (p > 0.1) — where the single-layout run had read `small` +3%,
  which the pooled one refuted.
- **An `any` value's string carved without interning.** The strings that
  reach an `any` are mostly unique, so `parseAny` takes them from the slab
  without the table's hash and probe; member names, which repeat, keep the
  table. `generic` **−5.0%**, `twitter` level.

- **The any decoder as recursion.** Asked to take `generic` further, on
  the ground that go-json does nothing there a pure Go decoder cannot:
  its loop body was 11.6 µs of the row against go-json's 5.3 by the two
  profiles side by side, and the costliest line was the append of an
  entry literal, which the compiler builds on the stack and moves into
  the slice through the write barrier's typed copy (`runtime.wbMove`, a
  call per member while the collector runs — read off the disassembly).
  The decoder is now a function per kind of container, the way go-json's
  is, with the containers made once at their close, sized exactly — the
  map from the entry stack, the slice from an element stack — and every
  push a store into a slot. `generic` **−5.8%** (n=8). Writing the entry
  field by field into the old loop had given −2.8%: the frame stack and
  the attach loop behind a pointer were the rest.
- **A member name in two words.** `parseKeyString` settles a plain name of
  up to fifteen bytes and its colon by `shortName`'s two words and
  `AfterName`'s inline test; the general path's three calls take the
  rest. `generic` **−4.9%**.
- **Values not interned.** Every string value paid the table's hash, probe
  and compare for a hit that comes on names, which repeat, far more than
  on values. `ParseStringStrict`, `ParseStringWith`, `ParseStringCached`
  and `ParseStringValue` carve the value from the slab and leave the
  table to the names (map keys, and the names an `any` object reads).
  `obj-record` **−19%**, `unique-strings` **−15.5%**, `small` −6.4%,
  `page-12k` −3.6%, `twitter` −2.1% at 261 KB per call from 248 — the
  strings that repeated; the `text-*` rows, whose eighty byte lines
  repeat and were deduplicated, **+6 to +15%** pooled (`text-ascii` 3.1 →
  3.6 µs, its bytes per call doubled). The trade is a few percent of
  memory on a document whose values repeat, for a fifth of the time on
  one whose values do not; a decoder that wanted the old behaviour would
  keep a hit counter and intern while it pays, which was not built.
- **A map's repeated name settled at the insert.** The strict map decoder
  looked a name up before decoding the value and inserted it after, two
  hashes per member; a map that was empty when decoding began says
  whether the name was new at the insert, since it does not grow.
  `map-string-1k` **−12.5%**, `obj-map` **−16.5%**, `map-int-1k` −7.9%,
  `map-items-in` −6.8%, `page-12k` −6.0% (with the interning change).
- **`map-items-in`**, the map-items map behind a struct, added to
  `bench/shapes`: a top-level map has no direct path, and `Catalog` puts
  the same fifty entries behind a member, where the generated decoder
  reads the map itself. In one process: odjson 30.3 µs, go-json 34.3,
  sonic 38.4 — where the top-level `map-items` reads 40.4 / 34.0 / 35.4.
  `page-12k`, which is the top-level `array-items` behind a struct, reads
  25.7 against go-json's 29.9 the same way.

- **The encode side, asked for after the decode.** go-json's encoder gained
  a SIMD scan of the string (`string_scan_amd64.s`) and a compaction fast
  path for a marshaler's output; against odjson it was ahead on two encode
  rows, `text-ascii` (0.84×) and `map-items` (0.94×, a top-level map,
  which is json/v2's row). Two things were taken. **The map sort** above,
  which the semantics section had recorded as a deliberate departure and
  the shapes section as the whole of the dictionary rows' deficit, is now
  made only where the caller asks for it or where the options cannot be
  seen: `map-string-1k` **−61%**, `obj-map` **−34%**, `map-items-in` −9%,
  `page-12k` −4%. **A long string is judged before it is copied**: the
  fused scan-and-copy stores each word as it judges it, the right shape
  for the twenty byte strings a document is full of, but on thirty-two
  bytes or more the words are now read first and the clean prefix goes in
  one memmove, thirty-two bytes a step. Pooled, n=8: `text-ascii`
  **−10.8%**, `unique-strings` −6.5%, `twitter`, `small`, `page-12k`,
  `obj-record` level, `text-latin` and `text-ascii-short` +1.6%.
  `text-ascii` still reads 2.27 µs against go-json's 1.67: what is left
  there is the SIMD scan, and the allocation of the result, which is
  json/v2's.

**The second sitting of the round against its first end (`bf8d08d`), one
layout, n=4:** `obj-record` −21%, `obj-map` −17%, `obj-long-names` −18%,
`text-ascii-short` −23%, `unique-strings` −17%, `map-string-1k` −13%,
`page-100k` −11%, `page-12k` −12%, `array-pages` −11%, `generic` −8%,
`array-items` −8%, `map-items` −6%, `twitter` −4%, `small` −3%,
`skip` −5%; against that, `text-ascii` +14%, `text-cjk` +5%, `text-latin`
+6%, `int-small` +13%. Pooled over four layouts, n=8, the last four read
+15%, +11%, +6% and +6% (p=0.02), `twitter` −2.2%, `small` −3.2%, and the
other integer rows level: the text rows are the interning trade above,
and `int-small`, whose path nothing touched, is within what a
regenerated file moves.

**The branch against `ad0861e`, one layout, n=4, every shape** (first
sitting, before the items above): `generic`
−17%, `skip` −23%, `text-escaped` −52%, `numbers` −54%, `int-large` −73%,
`uint-large` −72%, `float32` −61%, the `page-*` rows −4 to −7%,
`array-items` −4%, `array-pages` −4.5%, `deep-nest` −4%, `int-18` −6.5%,
`int-small` −4%; the rest within ±3% but the string rows the fused
scan's first form had cost, which the pooled run above put back to level.
In the re-measured shapes tables above (2026-09-30, the round's tree),
go-json v0.11.1 is left ahead on five decode rows — `skip` 0.77× (from
0.56×), `sparse` 0.79×, `map-items` 0.88× (top-level, `json/v2`'s map
around the generated `Item`), `generic` 0.90× (from 0.66×) and `small`
0.93× — level on four, and behind on the other 18, `numbers`,
`text-escaped`, `int-large`, `uint-large` and `float32` among them, where
it had been ahead by 1.4–2.6×.

**Rejected, with numbers:**

- **The unknown member in one call** (`SkipUnknownV2`: the duplicate check,
  the whitespace and the skip, with the compound skip's names and levels
  taken from the cache's scratch instead of two kilobytes of stack): `skip`
  **level** (+1.4%), `page-3k` +6%. The unknown member's 37 ns are the
  name parse and json/v2's duplicate tracking, which go-json, under
  `encoding/json`'s semantics, does not do at all; fewer calls do not
  reach it. Two lessons on the way: the first form gave the cleanup back
  through a deferred closure that captured the loop's slices, and the
  loop's state left the registers — `twitter` **+21%**; the second forgot
  to publish the list the skip had grown, and every skip grew it again
  from the published length — `twitter` **+14%**, one `growslice` per
  level.
- **The `any` decoder's duplicate name raised at the name**, where
  jsontext raises it, by a 64 bit filter per object like `UnknownName`'s:
  `generic` **+3.5%**, for a difference in *which* error a document with
  both a repeated name and a later fault gets, never in whether it is
  refused. The map's insert at the object's close says whether a name was
  new for nothing, and that is where the error stays. On the way, the
  error-path cleanup (`anyFail`, which clears the entries a failed
  document left in the cache's stack) was inlined at fifteen sites and
  cost `generic` **+16%** — a clear in each and its arguments live across
  the loop; out of line it costs nothing.
- **A hashed dispatch over the member name's first word**, in place of
  the decision tree, for the names that fit one word with both quotes:
  `NameWord` masks the word at the closing quote, a multiplier found at
  generation time makes a perfect hash of the struct's names into 128
  slots, and a `switch` on it compiles to a jump table (checked in the
  assembly: `JMP (CX)(DX*8)`), with the one full compare in the case.
  Tried by hand on `Sparse`'s thirty-three names, the shape where the
  tree's branches are least predictable: `sparse` **+0.9%** with the mask
  as a call and **+5.1%** with the load in the caller and the mask at
  cost 85, against the tree. The tree's byte switches predict better
  than the indirect jump does, on a document whose names come in a
  sorted order even when their set varies; whatever `sparse` pays against
  go-json, it is not the dispatch.
- **`GOGC=off` as a mutator measurement**: it moves odjson's `generic`
  from 58 to 76–85 µs and go-json's not at all, because every allocation
  then touches fresh pages, and odjson's chunks are the larger pages. The
  gctrace live-heap figure and the in-use profile were the measurement
  that found the leak; the `GOGC=off` run was noise about page faults.

**What is left, by the profiles.** `skip`'s remaining gap to go-json is
strictness: UTF-8 and duplicate names in what is skipped, which
`encoding/json` does not check and json/v2 does. `sparse` (0.78×) is
random subsets of thirty-three names; the hashed dispatch above, which
was the obvious reading of it, lost to the tree, so what it pays is
elsewhere — the pointer per present member and the null test before
each are the next things to time. `twitter-compact` (0.93×) is
the strict skip's rate against an AVX2 scan that checks nothing. The
collector's share of a decode is the bytes allocated per call, which the
target type dictates, plus whatever is retained — which is what the box
chunks were.

### The small payload against go-json

The fifth round left `small` as the one payload row go-json v0.11.1 led
(0.94× in the tables, 0.98× in `bench/ab`), and the question was why, and
whether it could be taken. Measured on `perf/decode-round5` after
`334fa15`, the same machine as the tables; every A/B below is pooled over
four `-randlayout` builds a side, n=12, unless it says otherwise.

**Where the 581 ns went.** An empty document through the same harness
prices the entry point alone: `json.Unmarshal(` `{}` `)` from
`encoding/json/v2` with the generated method reads **121 ns**, go-json's
**76 ns**, and `-direct`'s `UnmarshalBook` **15 ns**. The profile of the
first is json/v2's before it reaches the generated code — the decoder's
`reset`, the `HashTrieMap` lookup of the type's arshaler, the
`sync.Pool` get and put of the decoder, the `TypeAssert` to
`UnmarshalerFrom` — with odjson's own 14 ns (the cache pool, the direct
path's checks) at the end; against go-json's entry that is about 45 ns
odjson cannot reach. The members themselves, `odjsonParseV2` on the 365
bytes with a warm cache, read **372 ns with five allocations**: the
`[]int`, `[]string`, `[]float64` and `[]bool` fields and the `[]Author`,
each `make` at its hint's capacity. go-json's parse of the same members
was about 20–30 ns slower. So the row was the entry point's 45 ns less
the parse's 25: level, go-json ahead.

**Kept**, in the order taken, each as a commit:

- **Integers read a word at a time** (`wordDigits`): the first eight
  bytes of a literal are tested for digits with one SWAR mask and folded
  in three multiplies, the byte loop taking the rest. `small`'s
  eight-to-ten digit ids are the case; a form that put the word path in
  the generated code as well made the parse micro worse (330 → 386–480
  ns, since a literal longer than the word was then read twice) and was
  dropped.
- **The member loop dispatched by `goto`**: each member is a labelled
  block that the raw name tree and the general `switch` jump to, and that
  jumps to the separator, so a settled name no longer walks the chain of
  conditions between the match and its value. With it, `UnknownNames`
  keeps its first-call allocation out of line so that the call every
  object makes inlines.
- **A struct element decoded in its slot**: the slice is extended by one
  within its capacity and the element decoded there, rather than in a
  local that `append` copies.
- **A field's hinted slices carved from chunks**: `CarveSlice` takes a
  slice of scalars from the byte slab, `CarveStrings` a `[]string` from a
  chunk of string headers, `CarveElems` a `[]Author` from a chunk of that
  struct kept per field through its `CapHint`. The parse of `small`'s
  members goes from five allocations to none. A first form of the string
  carve took the headers from the any decoder's per-document box chunks
  and cost `small` **+6.6%** at 555 → 748 B per call — a chunk per
  document is an allocation per document — which is why the two new
  chunks are kept across documents, as the slab is, with the retention
  that implies (a chunk's tail pins what its earlier elements point at
  until the chunk is used up).
- **A short string one call up**: `ParseStringV2` settles the string
  whose closing quote is inside the word after the opening one itself,
  and stores that word whole at the slab's tail with one eight byte copy
  (`allocWord`, written out at the site because a call would not
  inline), rather than dispatching to a parser that finds the same case
  and copies it with a memmove. Parse micro 336 → 320 ns.
- **A carve at the hint's exact capacity** (`CarveCap`): `CapFor` rounds
  a hint up to four elements, which is right for an allocation — a
  smaller object costs the same — and wrong for a carve, which costs no
  time either way but bytes the collector paces by: `small`'s five carved
  slices reserved a hundred bytes they never filled. Bytes per decode
  592 → 485, parse micro 320 → 294 ns; in one process the row moved
  525 → 512 ns, and the pooled A/B of the change on its own reads `small`
  −1.7% with the other five rows level.

The members' parse reads **294 ns, no allocations**, from 372 and five.
Pooled against `334fa15`, before the exact carve: `json/v2` **`small`
−6.2%** (598 → 561 ns), **`medium` −4.0%**, `twitter` level (p=0.22);
`encoding/json` `small` −2.7%. The `Marshal` `small` rows read −6%, which
is the regenerated file moving an untouched path (see "Measurement
notes"). Against go-json in one process (`bench/ab`) the `small` decode
reads **506 ns against 568**, 1.12×, in the sitting that re-measured the
tables (n=5), and 512 against 579 at n=10 on its own. By the tables'
method — `bench/gen` against `bench/plain`, two binaries, medians of ten
— it reads 530 against 550, **1.04×**, and the two binaries run alone
read 522 against 568 (1.09×): go-json's own row lands 18–29 ns lower in
`bench/plain`'s process than in `bench/ab`'s or on its own, odjson's up to
16 ns higher, which is the drift "Measurement notes" records between
processes. So the row is *ahead by every method, by 4% in the tables and
by 9–13% in one process or one row per process*; the tables at the top of
this page are the re-measure.

**The `encoding/json` `twitter` and `medium` rows read +5.6% and +4.6% in
that A/B**, and a bisect over the codegen (each toggle pooled, n=8)
placed all of it on `CarveElems`: without it `encoding/json` `twitter`
reads −4.3% and `json/v2` `small` +3.9%. The cause is not what the call
does. A counter put the calls at **two per `twitter` document**, at 106
ns each with the timer in them; making the runtime function return
`make` while leaving the generated code alone gave the fast row back
only when the compiler inlined it, and `//go:noinline` on that same
`make` brought the slow row back; dropping the chunks per document,
a 16 KiB chunk, a chunk of exactly n, a slot-indexed lookup in place of
the type key's linear search, and folding `CapFor` into the call all
read the same as the original. The assembly of `URL.odjsonParseV2` with
and without the call differs in a register assignment, eight bytes of
frame and every branch offset after the site — 33 bytes of size — and in
nothing else. The row is placement: where the strict=false branches of
that function and `Entities`' land relative to a fetch boundary, which is
the same effect "Measurement notes" records for a regenerated file, here
landing on two rows in the same direction. It is reported here rather
than engineered around, because the next edit to those functions moves
it again; the `json/v2` rows, which run the same functions through the
direct path, are unmoved.

**Rejected:** the string carve from per-document chunks and the inline
word-digit codegen above; the typed-chunk variants, none of which moved
a row; and **a small nested struct's loop written into its parent's
decoder** in place of the call (`Author` into `Book`, one level, eight
members or fewer), taken up for the 6 ns an `Author` object's call and
prologue looked like in the profile: the members' parse read **314 ns
from 291**, the row 547 against 512 in one process and 529 against 522
alone, pooled `small` **+2.9%** (p=0.000) with the `encoding/json`
`twitter` and `medium` rows −4.7% / −3.3%, the placement effect above
moving the other way. What the call costs is the loop's own machinery —
the name list, the seen bits, the separator switch — which the fusion
keeps, and what it adds is a parent four times the size (each nested
loop written into both decoders, for the member and for the slice
element) and its register pressure. **What is left**, by the `{}`
measurement, is json/v2's entry —
the 45 ns between its `Unmarshal` and go-json's, on a row of 530 — and
it is the reason `-direct`'s `UnmarshalBook`, which pays 15, is the entry
point that is clearly ahead on a document this small: 394 ns against
go-json's 550 in the same sitting, 1.40×. Through `json.Unmarshal` the
row cannot read more than about 1.10× by the tables' method while that
entry stands, and the tables' two processes disagree about go-json's own
row by more than what remains.

### What `encoding/json/v2`'s entry costs, line by line

The 45 ns above were then priced exactly, and the question asked whether
anything odjson does could shorten them the way the direct path
shortens `jsontext`'s token API. It cannot: the direct path works because
`UnmarshalJSONFrom` *is called*, and can reach into the decoder from
inside that call; the entry cost is everything `Unmarshal` does on the
way to that call and on the way back, in code odjson never executes.
What follows is the measurement, and what a change to json/v2 itself
would buy, so that the number is a fact rather than an estimate.
Measured 2026-10-01 on `perf/decode-round5` at `61d99d9`, go1.27.1, in
one `bench/ab` process with a fresh `new(gen.Book)` per call (the
temporary benchmark is not kept); n=16 where a p-value is quoted.

**Three entry points on `{}`.** A type whose `UnmarshalJSONFrom` costs
only the direct path's begin and end (nothing of odjson's inside)
prices json/v2's own entry at **57.8 ns**. With the generated `Book`
method, `json.Unmarshal` reads 121.8, of which `new(Book)` is 46, so
odjson's share of the method is **18 ns**: the `StringCache` pool's get
and put (about 10), the direct path's checks (about 4) and the parse of
the two bytes. go-json's `Unmarshal` on the same value reads 70, an
entry of **23 ns**; `-direct`'s `UnmarshalBook` 64, the same 18 as the
method. So the row's structural gap through `json.Unmarshal` is 57.8
against 23: **35 ns of json/v2, plus odjson's 18 against go-json's 23**.

**Where the 57.8 ns go**, from the profile of the no-op type (line
level, `pprof -list`; a nanosecond is about 58 ms of the 3.39 s in
`Unmarshal`):

| Step | ns | What it is |
| --- | ---: | --- |
| `getBufferedDecoder` | 14 | `sync.Pool.Get` (2.5) and `decoderState.reset` (10): three stack resets, the `decodeBuffer` and `jsonopts.Struct` copies |
| `lookupArshaler` | 11 | `sync.Map.Load` on the `reflect.Type`: `nilinterhash`, the `HashTrieMap` walk, `efaceeq` |
| the method wrapper | 15 | `reflect.TypeAssert[UnmarshalerFrom]` (8: `getitab`, `itabTableType.find` — the generic assertion does not get the per-site cache a plain `x.(I)` gets), `Value.Addr` (4.5: `ptrTo` resolves the pointer type through `resolveTypeOff` every call), the depth and flag bookkeeping (2.5) |
| `checkEOF` | 5 | `consumeWhitespace` reaching `fetch`, which returns `io.ErrUnexpectedEOF` because there is no reader |
| `putBufferedDecoder` | 3.5 | `sync.Pool.Put` |
| `Unmarshal` / `unmarshalDecode` | 5 | `reflect.ValueOf`, `Elem`, the kind checks, the calls |

**What a change to json/v2 would buy** was measured by building the
same benchmark with `-overlay` over `GOROOT`'s `arshal.go`,
`arshal_methods.go` and `jsontext/decode.go`, each change behind an
environment switch so that one binary measures all of them. The
overlay binary with every switch off reads 3–5% above the stock one on
the json/v2 rows (57.7 against 55.1 ns on the no-op type, 518 against
504 on `small`, interleaved, n=16) and 2% above it on go-json's: a
different binary, the layout drift "Measurement notes" records, which
is why every comparison in the table is within the overlay binary. On
the no-op type, n=16:

| Change | `{}`, no-op type | `{}`, `Book` | `small` |
| --- | ---: | ---: | ---: |
| stock | 57.8 ns | 121.8 ns | 504 ns |
| **A** — a one-entry last-type cache in front of `lookupArshaler` | −7.6 ns (−13%) | −8.2 | −19 (−3.8%) |
| **B** — `reset` stores its fields rather than copying two structs (B1), and skips the options join when there are none (B2) | −5.8 (−10%); B1 alone −3.2, B2 alone −3.6, in a second build | −7.4 | −6 (−1.2%) |
| **C** — the wrapper asserts `va.Addr().Interface().(UnmarshalerFrom)` at a fixed site instead of `reflect.TypeAssert` | −3.6 (−6%) | −5.0 | −15 (−2.9%) |
| **D** — `checkEOF` reads the buffer directly when there is no reader | −3.7 (−6%) | −2.8 | −4 (−0.8%) |
| B + C + D | −11.8 (−20%) | −12.1 | −15 (−3.0%) |
| A + B + C + D | **−19.0 (−33%)**, 38.8 ns | **−20.2**, 101.6 ns | **−39 (−7.7%)**, 465 ns |

go-json's rows in the same binary stay within 2% of the switched-off
run in every column, as they should. With all four, `small` in one process reads 465 against
go-json's 567: 1.22× where the stock entry reads 1.12×.

Two of the four are honest proposals and two are bounds. **C** keeps
the allocation count (0 on the no-op type, 1 on `Book`); its cause is a
runtime matter — `reflect.TypeAssert` to an interface goes through
`getitab` on every call, where a type assertion at a fixed call site is
cached per site since Go 1.22 — and json/v2 chose `TypeAssert` so that a
non-pointer-shaped value does not allocate through `Interface()`, so a
change there would be conditioned on the value being pointer shaped,
which `va.Addr()` always is. **D** is equivalent only when the decoder
has no reader, which is the gate. **B** changes no semantics (a join
over no options is a no-op), and its two edits were measured apart in a
second build: the field stores are 3.2 ns and the skipped join 3.6, 4.8
together, so the 460 ms the profile put on the `decodeBuffer` line was
partly that copy — the disassembly is a plain 80-byte copy through a
stack temporary, with a write-barrier check — and partly skid from the
call before it. **A** is a bound, not a proposal: with two types
alternating it thrashes — +24% and an allocation per call for the
cache entry — so what it says is that a perfect arshaler lookup is
worth 7.6 ns, and a real one would be the `sync.Map` made cheaper for a
pointer key, not a last-type slot.

**What odjson's own 18 ns could become.** The cache pool's 10 ns is
`sync.Pool`'s get and put, which in pure Go is the floor for a
per-goroutine object: an atomic slot would cost two locked instructions
against the pool's pinned local, which is an argument, not a measurement,
and it was not measured; keeping the cache inside the pooled
`jsontext.Decoder` (the true analogue of the direct path) would save
those 10 ns, 2% of the row, and every slot it could ride in — the
slices `state.reset` truncates and keeps — is one the token-driven
fallback writes. Not built. The direct path's checks are four loads and
a compare. So odjson's side stops at 18 against go-json's 23, and the
row's remaining gap through `json.Unmarshal` is json/v2's 35 ns, of
which about 19 are reachable by the four changes above and the rest —
the decoder pool, `reflect.ValueOf` and `Elem`, `Value.Addr` — is what
an `any` argument and a pooled decoder cost by construction. Through
`json.Unmarshal` the row stays where the previous section left it;
through `UnmarshalBook` it is 1.40×. B, C and D were then written as one plain patch to
`arshal_methods.go` and `jsontext/decode.go`, without switches, under
which `encoding/json/...`'s own tests and this repository's whole suite
pass; pooled over four `-randlayout` builds a side (n=24, three rounds,
`bench/ab`'s rows), it moves the `json/v2` `small` decode **−4.8%**
(530 → 504 ns) with go-json's rows unmoved (p=0.56 / 0.87), 1.13× over
go-json's 570 in that pool. The patch and the write-up are not filed
from here: whether to propose them is the maintainers' question to be
asked, not this repository's to answer.

**Two more places the row could have hidden something, and did not.**
The members' parse into a *reused* `Book` reads 242 ns, into a fresh one
376 (the same call, `bench/gen`, `GetStringCache` and `PutStringCache`
around it), and `strict` is worth 4–11 ns of either, so json/v2's
checks are not the premium. The 134 ns between them is `new(Book)` (48)
and the collector: with `GOGC=off` the fresh parse reads 316 and the
full `json/v2` row 459 from 511, and with `GOGC=800` `bench/ab`'s rows
read **451 against go-json's 504** from 504 against 567 — both sides
carry a collector's share of about 10%, and the ratio does not move
(1.12× either way). What is left of the fresh premium after the
allocation and the collector is about 33 ns: the five carves and the
writes into a zeroed object. Neither is a lever that reaches "clearly
ahead" through `json.Unmarshal`.

### The Go 1.28 round

Go 1.28 makes `simd` and `simd/archsimd` part of the standard library. This
round took odjson to that release and put vectors where they pay. Measured
2026-12-25 with go1.28rc1 on the Ryzen 9 7950X (AVX2 and AVX-512); medians of
nine interleaved runs over three `-randlayout` builds. "Before" is the tree
this round started from with its gate opened to 1.28, "after" is this round's:

| | plain library | before | after | after against plain |
| --- | ---: | ---: | ---: | ---: |
| `encoding/json` Marshal `twitter` | 1× | −62.3% | −69.8% | 3.3× |
| `encoding/json` Marshal `medium` | 1× | −63.4% | −65.5% | 2.9× |
| `encoding/json` Marshal `small` | 1× | −61.1% | −64.2% | 2.8× |
| `json/v2` Marshal `twitter` | 1× | −66.8% | −70.8% | 3.4× |
| `json/v2` Marshal `medium` | 1× | −67.6% | −69.4% | 3.3× |
| `json/v2` Marshal `small` | 1× | −63.6% | −66.1% | 2.9× |
| `encoding/json` Unmarshal `twitter` | 1× | −26.7% | −53.8% | 2.2× |
| `encoding/json` Unmarshal `medium` | 1× | −14.9% | −51.3% | 2.1× |
| `encoding/json` Unmarshal `small` | 1× | −38.1% | −57.6% | 2.4× |
| `json/v2` Unmarshal `twitter` | 1× | −66.2% | −70.9% | 3.4× |
| `json/v2` Unmarshal `medium` | 1× | −60.5% | −65.4% | 2.9× |
| `json/v2` Unmarshal `small` | 1× | −72.6% | −73.2% | 3.7× |

On go1.27.3, which has no vectors, the three `encoding/json` decodes are
−32.6% / −38.5% / −25.6% against the tree before, and the other nine rows are
level. There is no row against sonic: the version `bench/go.mod` pins does not support Go
1.28 and falls back to `encoding/json` there, which is also why
`TestGeneratedMatchesReflection` and `TestShapes` in `bench/` fail on 1.28 for
their sonic entries, before this round as after it. The measured tables at the
top of this page are Go 1.27.1's and were not re-run.

**What a release does to an unverified odjson.** With the gate shut, go1.28rc1
runs the same generated code 2.3–4.8× slower. `jsontext`'s source was read
against 1.27's before widening it: `state.go` and the flag words are
unchanged; a coder reset over a reader or a writer now always holds a non-nil
one, which the direct path declines as before; the rest is error text and the
encoder's buffer handover.

**The largest win is not a vector.** Under `encoding/json` json/v2 validates
the whole input before calling a method, and odjson then had `jsontext` read
every member again. It now parses the validated bytes on the direct path. The
error for a value that does not fit keeps its type and text, and its offset is
now the document's, where it
used to depend on how the value had been read.

**The kernels.** `archsimd`, whose types have a fixed width, rather than the
portable `simd`: that one is compiled once per width behind a dispatching
wrapper that does not inline, and a string is too short to pay for a call.
Each kernel either finishes or hands the value back, and the scalar code
judges what is handed back from its start, so every error and offset comes
from one place.

- *Encoding a string.* Up to 32 bytes are one load, one store and one
  comparison; up to 64, two that overlap. Text that is not ASCII is validated
  with Keiser and Lemire's three-table lookup in the same pass.
- *Decoding a string.* The vector is stored at the slab's tail as it is
  tested, and kept if the first byte of interest is the closing quote. Escapes
  are decoded in one loop with the runs between them.
- *Skipping a value.* `skip_amd64.go` turns blocks into token positions the
  way simdjson does, checks the grammar over them, and compares the hashes of
  an object's names sixteen at a time instead of filtering them one by one.
  With AVX-512 a block is one register, and `VPCOMPRESSB` extracts the
  positions.

**What had to be measured to be believed**, in cycles read from the
performance counters, which tell a 1% change from noise in seconds:

- *A branch at sixteen bytes cost more than the vectors saved.* The first
  encode kernel left strings under sixteen bytes to the scalar loop, and every
  `page-*` shape got 3–11% slower with the instruction count level: their
  names are ten to twenty-five bytes long, and the branch was a coin toss.
  Loading 32 bytes whatever the length, and shifting the ones past the end out
  of the mask, turned those rows into 3–10% wins. The load goes past the
  string only inside its own page, as `bytealg` does, and never in a build
  with a sanitizer.
- *An AVX2 bitmap alone made the skip no faster than words* (111 µs against
  110). Extracting positions bit by bit was half of it. AVX-512 took that to a
  third of the cycles; keeping the member loop in registers, in a function of
  its own, took as much again. With the AVX-512 tier
  forced off, `json/v2` decodes `twitter` 7% faster than before rather than
  17%, `skip` is level rather than 6% faster, and the rows that skip little
  read the same on both.
- *Restarting the string scan after every escape* cost `text-escaped` 49% on
  decode; the fused loop reads −11 to −13% instead.
- *One call per line of indentation* (`SkipLine`) in place of the two inlined
  helpers was within 1.5% either way on every row, and was dropped. Spelling
  the tests for a null and for whitespace in the generated code was kept
  (−1.7% `twitter`, −3.7% `medium`): a decoder with some forty members is past
  the size at which the compiler stops inlining into it, and each had become a
  call per member.

Over the 27 synthetic and reference shapes and the characteristic ones, in
cycles against the tree before: decoding text under `json/v2` is −41% to
−57%, records of short strings −44% to −47%, pages −7% to −17%; encoding text
is −12% to −69%, pages level to −9%. `text-escaped` encodes 6–12% slower under
`json/v2`, a mispredicted branch per escape on either path; numbers,
booleans and nesting have no kernel and are level.

**What is not covered.** arm64 and wasm have `archsimd` types in 1.28 too, and
no kernel here: nothing was available to measure one on.
`GOEXPERIMENT=nosimdstable` and `-tags odjson_safe` compile the kernels out.
`TestSIMD*` in `odjsonrt` holds every tier the machine has to the scalar code,
and `TestSIMDNeedsOnlyAVX2` disassembles the package: on a machine with
AVX-512 a stray instruction of it in the AVX2 tier runs and says nothing, and
one did (`Mask16x16.ToBits` is `VPMOVW2M`) until that was looked for. No
AVX2-only machine or emulator was at hand to run the tier on.

## Measurement notes

The measured tables, the ratio tables, the floor table and the shapes
tables with a column per library on this page were re-measured on
2026-09-30 on an AMD Ryzen 9 7950X, Linux, Go 1.27.1, on
`perf/decode-round5` at `ea59374` — the fifth decode round, with
`goccy/go-json` at v0.11.1 — in one sitting: `bench/plain`, `bench/gen`,
`bench/easyjson` and `bench/gojay` at `-count=10`, `bench/ab` at
`-count=5`, `bench/floor` at `-count=10` and `bench/shapes` at `-count=6`
with `ODJSON_BENCH_CORPUS` set, so that `canada` and `citm` ran in the same
process as the rest, each binary built once and run alone, one after
another, on an otherwise idle machine. Every row of every library is from
that sitting, so no ratio on this page is computed across two runs.

Not re-run in that sitting, and so still the earlier figures: the
`bench/shapes` gen-against-plain table under "What the other shapes say"
(2026-09-13, `7d57f14`, with its own re-runs and the text round's cells —
it has no column for any third-party library, and its paragraphs compare it
cell by cell against the tables before it), and the `odjson_safe` figures
below (from that 2026-09-13 sitting too). The percentages inside the round
sections are each round's own interleaved A/B, taken on that round's tree;
a percentage between two separately built binaries is not one this page
trusts, and none is quoted.

The `bench/plain` / `bench/gen` tables are one run. Every row quoted from
them is within ±3% by `benchstat` but simdjson-go's `small` decode (±7%
in the 2026-09-30 `ea59374` sitting) in `bench/plain`; the `encoding/json`
`twitter` decode in `bench/gen` read ±5% in the `1cbcbb1` sitting the
same day, a row the pooled runs of "The small payload against go-json"
found bimodal by layout, its samples split about 1.11 and 1.17 ms, and
±0% in the `286bdb4` sitting that replaced it; the ones outside ±3%
otherwise in `bench/gen` are the hosts' own rows over generated types
(±4–6%), which the tables do not quote. The
tables quote the medians because a re-run is a different measurement
rather than a better one: the 2026-09-13 sitting re-ran its wide rows
alone at `-count 20` and they came back 3–12% from the suite, about what
two runs of the suite disagree with each other. The sonic encode margins
above are stated as the weaker of the two methods for that reason.

The `bench/plain` and `bench/gen` tables come from two separate processes,
which is fine for the absolute figures but not for the small differences
between a generated row and its baseline: those are of the same order as the
drift between two runs, and their sign moves with `GOMAXPROCS`. For that
comparison use `bench/ab`, which measures both sides in a single process. Its
verdict on this run (`-count 5`): odjson wins every marshal and unmarshal row
on `encoding/json/v2` (4.04× / 4.66× / 3.86× on the encodes, 2.92× / 2.48× /
3.19× on the decodes, `twitter` / `medium` / `small` throughout) and on
`encoding/json` (3.50× / 3.75× / 3.60× and 1.34× / 1.20× / 1.56×), and
sonic's `small` unmarshal row (1.09×); it loses sonic's `medium` unmarshal
(0.95×), every go-json row (the `small` unmarshal 0.74×, where under
v0.10.6 it won by 1.07×), the `twitter` unmarshal on sonic and all of both
libraries' marshals. Against sonic's own path it is 1.16× / 1.46× / 1.09×
faster on the marshals and 1.46× / 1.77× / 1.76× faster on the unmarshals,
and against go-json's own path 2.00× / 1.51× / 1.42× and 1.05× / 1.00× /
0.98× — the same signs the tables above report, with the margins moved by
the distance between where the two binaries put each library's rows and
odjson's.

With the direct path compiled out (`-tags odjson_safe`), the same kind of
process — the 2026-09-13 sitting's, on `7d57f14`, `twitter` and `small` only,
since `medium` was not in it — puts `encoding/json/v2` at **0.90× / 1.09× /
1.10× / 1.59×**: the decode side still
wins and so does the `small` encode, by the headroom the ceiling section
measures, while the `twitter` encode is a 1.11× loss. That is what a
Go minor odjson has not verified yet costs, until a release widens the gate.

**Function and data layout move the small rows by more than most changes
do.** Two builds of the same source that differ only in `-ldflags=-randlayout=N`
read up to 3% apart on the `small` rows, and a branch that changes a
generated file shifts every row it cannot causally touch: in the September
2026 batch two decoder-only branches moved the json/v2 `small` encode by
-3.3% and -3.9% (p≤0.016) and the twitter encode by -1.8%, and two
encoder-only branches moved the `encoding/json` twitter decode by -5.2% at
p=0.000. Function order is what `-randlayout` randomises; the data the
generated file adds (its literals, a table) moves everything after it in
rodata, which no linker flag randomises. So a sub-5% comparison is made
like this: build every side four times with different `-randlayout` seeds,
run the four layouts interleaved across the sides and pool them, and read
a branch's *untouched* rows first — the largest move among them is that
branch's floor, and a row it does touch counts only at p<0.05 and above
the floor. `bench/ab`'s one-process ratio does not escape this: the
generated side and the reflection side share a binary, but not the
alignment of the generated code's own data.

Compare your own with
[`benchstat`](https://pkg.go.dev/golang.org/x/perf/cmd/benchstat) rather than
trusting a single run.
