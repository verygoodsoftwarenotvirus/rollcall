# rollcall

A Go static analysis tool that ensures struct literals are instantiated with all their fields. Catch missing fields at build time instead of discovering zero-value bugs in production.

## Installation

```bash
go install github.com/verygoodsoftwarenotvirus/rollcall/cmd/rollcall@latest
```

## Usage

```bash
rollcall -config .rollcall.yml
```

### Flags

| Flag | Default | Description |
|------|---------|-------------|
| `-config` | `.rollcall.yml` | Path to the configuration file |
| `-module` | *(auto-detect)* | Module path override (defaults to reading `go.mod`) |
| `-v` | `false` | Verbose output |

## Configuration

Rollcall is configured with a YAML file. Each check defines a source package containing struct types, a pattern to look for, and one or more target packages to scan.

```yaml
checks:
  - description: "Ensure all Params structs are fully populated"
    source_pkg: "internal/types"
    pattern_type: "struct_literals"
    type_filter:
      has_suffix: "Params"
    target_pkgs:
      - "internal/service"
      - "internal/api"

  - description: "Ensure all query builder args are complete"
    source_pkg: "internal/types"
    pattern_type: "function_call_args"
    target_field_name: "QueryBuilder"
    type_filter:
      has_prefix: "Create"
    target_pkgs:
      - "internal/database"
```

### Pattern types

- **`struct_literals`** -- checks that struct literals (e.g. `&Params{Field1: val}`) include all fields defined on the struct.
- **`function_call_args`** -- checks struct completeness within function call arguments, targeting a specific field name on the receiver (via `target_field_name`).

If `pattern_type` is omitted, both patterns are checked.

### Type filters

Type filters control which structs in the source package are checked. At least one must be specified:

| Filter | Description |
|--------|-------------|
| `has_suffix` | Struct name must end with this string |
| `has_prefix` | Struct name must start with this string |
| `contains_any` | Struct name must contain at least one of these strings |

Filters are combined with AND logic -- all specified conditions must match.

## Library usage

Rollcall can also be used as a Go library:

```go
package main

import (
    "log"

    "github.com/verygoodsoftwarenotvirus/rollcall"
)

func main() {
    checker := &rollcall.Checker{
        ModulePath: "github.com/your/module",
    }

    configs := []*rollcall.CheckConfig{
        {
            SourcePkg:   "internal/types",
            PatternType: rollcall.PatternTypeStructLiterals,
            TypeFilter:  func(name string) bool { return true },
            TargetPkgs:  []string{"internal/service"},
        },
    }

    if err := checker.Run(configs); err != nil {
        log.Fatal(err)
    }
}
```
