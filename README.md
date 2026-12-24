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

`-json` writes a sorted array of objects with `file`, `line`, `column`,
`level`, `rule` and `message`. Positions identify source locations.
Repeated identical findings at the same location collapse into one. Counts
describe static findings, not executed tests, skips or coverage.

## Writing tests

```go
func TestTransfers(t *testing.T) {
    t.Parallel()
    t.Attr("feature", "Transfers")
    t.Attr("story", "Retry a transfer")
    t.Attr("severity", "critical")
    t.Attr("tag", "money")
    t.Attr("tag", "idempotency")

    t.Run("Edge: a retry preserves the original balance", checkRetry)
    t.Run("Stress: simultaneous retries create one entry", checkConcurrentRetries)
}
```

Put attributes at the start of each test or callback. Calls to `t.Helper()`,
`t.Parallel()` and constant or type declarations may precede them. The
analyzer checks explicit attributes on groups and leaves. It checks required
and recommended keys on leaves only. All keys except `title` are available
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
    t.Attr("title", "An expired session cannot read the profile")
    // Exercise the operation and assert its outcome.
}
```

## Policy

Pass a single YAML document with `-config`. Omitted lists keep their defaults.
An empty list disables that set of presence checks. A key may occur in
only one list. The default policy is

```yaml
required: [feature, title, category]
recommended: [story, severity]
```

| Key | Values |
| --- | --- |
| `category` | `positive`, `negative`, `edge`, `boundary`, `stress`, `integration` |
| `layer` | `unit`, `integration`, `e2e` |
| `severity` | `blocker`, `critical`, `normal`, `minor`, `trivial` |
| `epic`, `feature`, `story`, `title`, `tag`, `invariant`, `issue` | Nonblank, single-line strings |

Attribute keys must be statically known. Unknown keys, invalid values,
duplicate singleton keys, misplaced attributes and placeholder titles such as
`case1` always produce errors. A numeric parameter such as `4.99` can appear
under a descriptive parent scenario. The analyzer cannot judge the accuracy
of prose.

## Scope

The analyzer follows `TestXxx(*testing.T)` in internal and external test
packages, nested direct `t.Run` calls, local named callbacks, methods and
simple factories returning a function literal. It checks immutable literal
slice and array tables with string values or direct struct fields, including
keyed rows. It does not model mutations, arbitrary wrappers, aliases of the
test handle or control flow through other function calls.

Computed names and values that cannot be verified and unresolved callbacks
produce `dynamic` warnings. An unresolved callback can supply its own
metadata, so its body receives no presence checks. Review such cases or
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
