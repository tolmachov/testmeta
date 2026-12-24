# testmeta

Check reporting metadata in Go tests before running them. The CLI uses a
type-aware Go analyzer. It loads test packages without executing their tests
or requiring a reporting service.

## Run locally

Build with Go 1.26 or later. Run the binary from the module being checked.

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
    // Exercise the operation and assert its outcome.
}
```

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
| `epic`, `feature`, `story`, `title`, `invariant`, `issue` | Nonblank, single-line strings |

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

It checks immutable literal slice and array tables, including keyed rows,
indexed elements and zero values in sparse tables. Strings and subtest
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
local category. A single multi-valued argument to `t.Run` is treated as an
unresolved callback. An unresolved callback can supply its own metadata,
so its body receives no presence checks. Review such cases or
use `-strict`. A test run is still needed to determine which scenarios ran.
The CLI does not publish reports or process runtime events.

## Development

```sh
go test -race ./...
go vet ./...
go run ./cmd/testmeta -strict ./...
```

The package exports `New(policy)` for Go analysis drivers and
`ReadPolicy` for strict YAML parsing. Drivers can use `IsWarning` with
a diagnostic category to apply the CLI's default severity mapping.
