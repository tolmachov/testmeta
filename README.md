# testmeta

Check Go test metadata before a run and generate Allure reports from the
resulting events. The type-aware linter loads packages without executing tests.
Both commands work locally.

## Run locally

Build with Go 1.26 or later. Run the binary from the module being checked.
The standalone checker reads Go compiler exports, then type-checks up to four
test packages at a time. Use the same Go toolchain to build and run the CLI so
it understands the compiler's export format. A cold Go build cache may require
compiling dependencies. For a tighter heap budget, try `GOMEMLIMIT=512MiB`
when running the CLI; this is a soft target, not an RSS cap. The golangci-lint
plugin uses its host's package loader instead.

```sh
go build -o "$HOME/go/bin/testmeta" ./cmd/testmeta
```

```sh
testmeta -audit ./...
testmeta ./internal/billing/...
testmeta -config testmeta.yml -json ./... > findings.json
```

The default package is `.`. Start with `-audit` for an existing codebase.
Use ordinary checks on packages that have adopted the policy. Add `-strict`
to turn all warnings into errors. The analyzer follows the active build
configuration, including tags specified via `GOFLAGS`.

| Exit | Meaning |
| --- | --- |
| 0 | No errors, or audit completed |
| 1 | Metadata violations |
| 2 | Invalid flags or policy, loading, analysis or output error, even in audit mode |

`-json` writes an array sorted by file, line, column, rule and message.
Each object includes `file`, `line`, `column`, `level`, `rule` and `message`.
Positions identify source locations.
Repeated identical findings at the same location collapse into one. Counts
describe static findings, not executed tests, skips or coverage.

## golangci-lint v2 module plugin

Import `github.com/tolmachov/testmeta/plugin` for its registration side effect
in a custom golangci-lint binary, or add `github.com/tolmachov/testmeta` with
that import path and a pinned version to the `plugins` list in `.custom-gcl.yml`.
The stock binary does not include this plugin.

```yaml
version: "2"
linters:
  enable: [testmeta]
  settings:
    custom:
      testmeta:
        type: module
        description: Check Go test attributes and scenario names
```

The plugin uses the default policy and takes no settings. It reports the same
violations as the non-strict CLI, without promoting `dynamic` or `recommended`
warnings to CI failures. Use the CLI for audits, strict mode or a custom policy.
Include test files and the build tags of the suites you want to check.

## Generate an Allure report

Run `testmeta allure` on the JSON event stream from `go test -json`. Run
the linter separately to enforce metadata requirements. Examples below
assume the built `testmeta` executable is on `PATH`.

To produce [Allure result files](https://allurereport.org/docs/how-it-works-test-result-file/)
using only the Go binary, run this in the module under test.

```sh
set -o pipefail
go test -count=1 -json ./... | testmeta allure -o allure-results
```

For a standalone HTML file, put [Allure 3](https://allurereport.org/docs/v3/)
on `PATH` or let npm supply the CLI for one command. This example uses a saved
stream, so you can regenerate the report without running the tests again.

```sh
go test -count=1 -json ./internal/billing/... > billing.jsonl
npm exec --yes --package=allure@3.34.1 -- testmeta allure \
  -html allure-report/billing.html -name "Billing" billing.jsonl
```

Open the HTML file directly. The tree groups tests by `layer`, `feature`,
`story` and `category`. The original Go test path identifies a scenario
across runs. Intermediate group names appear in the display name to
distinguish similar cases. Go replaces spaces with underscores. The
converter displays those as spaces, so set `t.Attr("title", ...)` for
exact wording. Parent attributes are inherited except for `title`.
Tags accumulate, and a child's category prefix overrides its parent.
Use `-count=1` for fresh execution times.

For native Allure 3 history, reuse one JSONL file per suite and environment.
Use a fresh directory URL for each published report. Allure appends
`index.html` and a test identifier to that URL when linking to an earlier test.

```sh
testmeta allure -html runs/42/index.html -history billing-history.jsonl \
  -history-limit 3 -history-base-url https://example.org/runs/42/ billing.jsonl
```

The first run creates the file. The next report includes earlier launches.
The limit defaults to 5 and must be at least 2. Larger values increase HTML size.
Keep the JSONL private as it can contain failure details. In CI, restore it before
generation and persist the updated file only after publishing the HTML.
Without `-history`, runs are independent.

- The input defaults to stdin. Supply a filename or `-` after the flags.
- Without `-html`, the results directory defaults to `allure-results`.
  Combine `-html` with `-o` to retain both formats. Use a new HTML path
  and a new or empty results directory for each run.
- Each completed leaf produces one result. A parent with its own failure
  can also produce a result. Packages without tests add no scenarios.
  Build failures, panics and interrupted tests appear as broken.
- Failed, broken and skipped results may contain test output (up to
  64 KiB per active test). Review diagnostics before sharing a report.
- Exit `0` means all reported scenarios passed or skipped. Exit `1` means
  a failed or broken result was written. Exit `2` indicates a conversion
  or CLI error, including empty, malformed or incomplete input. In CI,
  keep the `go test` exit status and run the reporting step even on failure.

## Writing tests

Classify a scenario along three independent dimensions. Use tags for
additional labels that may apply together.

| Key | What it describes | Default | Values |
| --- | --- | --- | --- |
| `category` | Scenario being exercised | Required | `positive`, `negative`, `boundary`, `edge` |
| `layer` | Scope of the test | Recommended | `unit`, `integration`, `e2e` |
| `type` | Property under test | Recommended | `functional`, `performance`, `security`, `reliability` |
| `tag` | Additional labels | Optional, repeatable | Any nonblank single-line string, e.g. `smoke`, `regression`, `concurrency`, `idempotency`, `recovery`, `stress` |

Use `boundary` for values at or around a limit and `edge` for other unusual
conditions. A test of the maximum transfer amount can be a `boundary`
scenario at the `integration` layer with type `functional`.

```go
func TestTransfers(t *testing.T) {
    t.Parallel()
    t.Attr("feature", "Transfers")
    t.Attr("story", "Retry a transfer")
    t.Attr("severity", "critical")
    t.Attr("given", "The transfer has already been recorded.")
    t.Attr("when", "A client retries the same transfer.")
    t.Attr("then", "The balance and ledger reflect exactly one transfer.")
    t.Attr("layer", "integration")
    t.Attr("type", "functional")
    t.Attr("tag", "money")
    t.Attr("tag", "idempotency")

    t.Run("Edge: a retry preserves the original balance", checkRetry)
    t.Run("Edge: simultaneous retries create one entry", func(t *testing.T) {
        t.Attr("type", "reliability")
        t.Attr("tag", "concurrency")
        checkConcurrentRetries(t)
    })
}
```

Put attributes at the start of each test or callback. Calls to `t.Helper()`,
`t.Parallel()` and constant or type declarations may precede them. Once
a subtest is registered, even inside an attribute argument, subsequent
attribute declarations are late.

The analyzer checks explicit attributes on groups and leaves. It checks
required and recommended keys on leaves only. All keys except `title` are available
to descendants. A child can override a parent value. Only `tag` may repeat
within one scope. Inheritance is a testmeta rule, not a change to Go's
runtime output.

A recognized prefix at the start of a subtest name supplies its category,
ignoring case. The rest supplies the title. A child prefix overrides its
inherited category. A local category must agree with that prefix. An explicit
title overrides the name, including for an opaque case identifier. A top-level
test with no subtests needs its own title and category under the default policy.

```go
func TestAccess(t *testing.T) {
    t.Attr("feature", "Authentication")
    t.Attr("story", "Expire sessions")
    t.Attr("severity", "critical")
    t.Attr("category", "negative")
    t.Attr("layer", "e2e")
    t.Attr("type", "security")
    t.Attr("title", "An expired session cannot read the profile")
    t.Attr("given", "The user's session has expired.")
    t.Attr("when", "The user requests their profile.")
    t.Attr("then", "The server refuses access.")
    // Exercise the operation and assert its outcome.
}
```

### Describe a scenario with Given/When/Then

Every `blocker` or `critical` leaf needs a precondition, an action and an
observable outcome. For other severities the description is optional.
Once any part is present, all three must be supplied.

```go
t.Attr("given", "The player has already received 100 gems for a payment of 100 Stars.")
t.Attr("when", "Telegram sends the same charge ID again.")
t.Attr("then", "The handler acknowledges the payment without crediting more gems or issuing a refund.")
```

Groups can share common parts with children. The analyzer uses the
effective severity and description after inheritance and overrides.
Missing parts produce a `scenario` error even without `-strict`.
Allure displays the three parts together in the description. Only the test
itself has a measured status and duration. The report tree uses `layer`,
`feature`, `story` and `category` directly.

## Policy

Pass a single YAML document with `-config`. Omitted lists keep their defaults.
An explicit empty list (`[]`) disables that set of presence checks. Empty
fields, null lists and null entries are invalid. A key may occur in
only one list. The default policy is

```yaml
required: [feature, title, category]
recommended: [story, severity, layer, type]
```

Missing recommended keys generate warnings. With `-strict` they become
errors. An invalid value is always an error, even for an optional key.

| Other keys | Values |
| --- | --- |
| `severity` | `blocker`, `critical`, `normal`, `minor`, `trivial` |
| `epic`, `feature`, `story`, `title`, `invariant`, `issue`, `given`, `when`, `then` | Nonblank, single-line strings |

Attribute keys must be statically known. Unknown keys, invalid values,
duplicate singleton keys, misplaced attributes and placeholder titles such as
`case1` always produce errors. A numeric parameter such as `4.99` can serve
as a subtest name under a descriptive parent scenario. An explicit
`title` must still be descriptive. The analyzer cannot judge the accuracy
of prose.

### Migrating existing tests

Explicit `category` values `integration` and `stress` are invalid. The
prefixes `Integration:` and `Stress:` now remain part of the title and
no longer supply a category.

1. Move `integration` to `t.Attr("layer", "integration")` and `stress` to
   `t.Attr("tag", "stress")`.
2. Choose the category that describes the scenario. For example, rename
   `Integration: accepts a valid card` to `Positive: accepts a valid card`.
   Set the test type separately according to the property being checked.
3. Run `testmeta -audit ./...` to find missing metadata. Put shared values
   on parent tests before enabling `-strict`.

An explicit YAML `recommended` list replaces the defaults. Add `layer`
and `type` to that list to adopt the new recommendations. If your project
requires either key, set both lists explicitly to avoid listing it twice.

## Scope

The analyzer follows `TestXxx(*testing.T)` in internal and external test
packages and nested calls on the current test handle. It recognizes
`t.Run(...)`, `(*t).Run(...)` and `(*testing.T).Run(t, ...)`, and the
same forms for attributes. It follows local named callbacks, instantiated
generic functions, methods and simple factories returning a function literal.

For subtest names and attribute keys and values, the analyzer recognizes
string concatenation, conversions between string types such as
`string(tc.language)`, and calls to the standard `fmt.Sprintf` with a
constant format. It supports `%%`, `%s`, `%d` and `%t` with matching basic
types, including values from nested tables. For example,
`fmt.Sprintf("Boundary: HTTP_%d/%s", status, tc.name)` can be checked
for each combination. Widths, flags, argument indexes and operands of
defined types that could implement custom formatting remain dynamic.

It checks immutable literal slice, array and map tables. Both `name` and `tc`
in `for name, tc := range map[string]testCase{...}` are resolved for the same
entry, independent of iteration order. A table write such as `cases[k] = v`
prevents expansion. Slice and array tables support keyed rows, indexed elements
and zero values in sparse tables. The table can also
come from a direct call such as `for _, tc := range retryCases()` when
a local function takes no parameters and its only statement returns
a slice, array or map literal. Strings and subtest
callbacks can be elements or direct struct fields, as in
`t.Run(tc.name, tc.run)`. A callback literal captures the rows in scope
where it was declared. Repeated implicit zero values share the location
of the table literal. For a name
or attribute built from several fields of a row, diagnostics point to the
rightmost nonconstant part of the concatenation, even if the row contains
a computed value. A computed operand outside the table, such as `t.Name()`
in `t.Name() + tc.name`, is reported once at that operand. The analyzer
follows local and package-level tables and unchanged copies of range
values, including `tc := tc` in parallel tests. A write or a possible
escape of the row's address makes its value dynamic. This includes
selecting a method that implicitly takes the row's address. Mutating data
through a pointer, slice or map field leaves the row's other fields intact.
The analyzer does not model mutations, arbitrary wrappers,
aliases of the test handle or control flow through other function calls.

Computed names and values that cannot be verified and unresolved callbacks
produce `dynamic` warnings. The analyzer warns about computed names even
with explicit attributes because an unknown prefix may conflict with a
local category. A single multi-valued argument to `t.Run` produces an
unresolved callback warning. For `t.Attr` the key cannot be determined, which is an error.
These rules also apply when the tuple includes the receiver, as in
`(*testing.T).Run(args(t))` or `(*testing.T).Attr(args(t))`.
An unresolved callback can supply its own metadata,
so its body receives no presence checks. Review such cases or
use `-strict`. A test run is still needed to determine which scenarios ran.
The analyzer checks source code. The Allure command processes runtime events locally.

## Development

```sh
go test -race ./...
go vet ./...
go run ./cmd/testmeta -strict ./...
```

The package exports `New(policy)` for Go analysis drivers and
`ReadPolicy` for strict YAML parsing. Drivers can use `IsWarning` with
a diagnostic category to apply the CLI's default severity mapping.
