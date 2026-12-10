# lazyreq

Go CLI + MCP server. Spec: `docs/spec.md`. Current design and plan:
`docs/superpowers/specs/` and `docs/superpowers/plans/`.

## Code style

- Functions: 4-20 lines. Split if longer.
- Files: under 500 lines. Split by responsibility.
- One thing per function, one responsibility per module (SRP).
- Names: specific and unique. Avoid `data`, `handler`, `Manager`.
  Prefer names that return <5 grep hits in the codebase.
- Types: explicit. No `any`, no `Dict`, no untyped functions.
- No code duplication. Extract shared logic into a function/module.
- Early returns over nested ifs. Max 2 levels of indentation.
- Exception messages must include the offending value and expected shape.

## Comments

- Keep your own comments. Don't strip them on refactor — they carry
  intent and provenance.
- Write WHY, not WHAT. Skip `// increment counter` above `i++`.
- Docstrings on public functions: intent + one usage example.
- Reference issue numbers / commit SHAs when a line exists because
  of a specific bug or upstream constraint.

## Tests

- Tests run with a single command: `go test ./...`.
- Every new function gets a test. Bug fixes get a regression test.
- Mock external I/O (API, DB, filesystem) with named fake classes,
  not inline stubs.
- Tests must be F.I.R.S.T: fast, independent, repeatable,
  self-validating, timely.

## Dependencies

- Inject dependencies through constructor/parameter, not global/import.
- Wrap third-party libs behind a thin interface owned by this project.

## Structure

- Follow Package Oriented Design (below).
- Prefer small focused modules over god files.
- Predictable paths: controller/model/view, src/lib/test, etc.

## Package Oriented Design

Source: https://www.ardanlabs.com/blog/2017/02/package-oriented-design.html

### Layout

- `cmd/lazyreq/`: the program. Startup, shutdown, configuration (env vars,
  paths, cwd), wiring of concrete dependencies, user-facing output. Its
  sub-packages hold program-specific code (cobra commands, MCP tool
  registration).
- `internal/`: business logic shared by the program's interfaces (CLI and
  MCP): running requests, env selection, search, save.
- `internal/platform/`: foundational packages specific to this project
  (YAML storage of collections, template rendering, secret store, masking,
  HTTP execution). They know nothing about the business rules.
- No `vendor/` and no Kit project: dependencies are managed with Go modules.

### Import rules

- `internal/` and `internal/platform/` never import `cmd/`.
- `internal/platform/` never imports `internal/` (outside platform).
  Platform packages may import each other.
- Root-level `internal/` packages do not import each other. If one seems to
  need another, question the design. If the import is still justified, move
  the imported package inside the one that imports it.
- Sub-packages of an `internal/` package are imported only by their parent,
  and siblings do not import each other.
- Question every import made just to share a type, and every import between
  packages at the same level.

### Policies

| | `cmd/` | `internal/` | `internal/platform/` |
|---|---|---|---|
| Set application policy | yes | yes | no |
| Log / read configuration | yes | yes | no (decouple: take it as a parameter) |
| Panic | yes | no | no |
| Errors | handle most of them here | wrap with context if not handled | return the root cause, no wrapping |
| Recover panics | only if integrity can be restored | only in goroutines the package owns | only in goroutines the package owns |
| Tests | integration focus; a test folder is allowed | unit focus, std `testing`, test files inside the package | same as `internal/` |

Handling an error means it is logged (or shown to the user), the program is
back to full integrity, and the error is not reported any further.

### Package review checklist

Before adding or moving a package, check: its location (see the layout
above), its dependency choices, the policies it imposes, how it accepts and
returns data (consistent value/pointer semantics; interface parameters only
when behavior is required, otherwise concrete types; no third-party types
leaking into the exported API), how it handles errors, its tests, and how it
recovers panics.

## Formatting

- Use the language default formatter (`cargo fmt`, `gofmt`, `prettier`,
  `black`, `rubocop -A`). Don't discuss style beyond that.

## Logging

- Structured JSON when logging for debugging / observability.
- Plain text only for user-facing CLI output.
