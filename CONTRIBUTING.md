# Contributing to json2pptx

Thank you for your interest in contributing to json2pptx! This document provides guidelines for contributing to the project.

## Development Setup

### Prerequisites

- Go 1.26.12 or later
- Go toolchain (`make lint` installs the pinned golangci-lint itself, into `bin/`)
- librsvg or resvg (for SVG-to-PNG chart conversion)

### Getting Started

```bash
# Clone the repository
git clone https://github.com/sebahrens/json2pptx.git
cd json2pptx

# Install dependencies
go mod download

# Build the project
go build ./...

# Run tests
go test ./... -v
```

### Running the Server

```bash
# Development mode
json2pptx serve

# With debug logging
LOG_LEVEL=debug json2pptx serve
```

### Docker Development

Docker provides a consistent development environment:

```bash
# Build and run with docker-compose
docker-compose up --build

# Run in background
docker-compose up -d --build

# View logs
docker-compose logs -f server

# Stop services
docker-compose down
```

**Development overrides** are automatically applied via `docker-compose.override.yml`:
- Debug logging enabled
- Examples mounted at `/app/examples`

The runtime image contains only the `json2pptx` binary (no Go toolchain), so run
tests on the host with `go test ./...` rather than inside the container.

**Rebuilding after changes:**

```bash
# Rebuild and restart
docker-compose up --build

# Force full rebuild (no cache)
docker-compose build --no-cache && docker-compose up
```

## Beads Workflow (Optional)

This repo uses [Beads](https://github.com/steveyegge/beads) (`bd`) for issue
tracking, but **Beads is opt-in local workflow state — it is not required to
build, test, or contribute to json2pptx.** The standard `go build ./...` and
`go test ./...` workflow above needs none of it.

A few things to know so the `.beads/` directory doesn't surprise you:

- **`.beads/` is local-only and gitignored.** It is not committed, so it will
  not be present in a fresh clone, and you should not assume any other
  contributor shares your local issue database. Nothing under `.beads/` is part
  of the source you build against.
- **You only need `bd` if you choose to use it** — for example, when a task
  explicitly asks you to track work in Beads, or you find it convenient for
  managing your own work items locally.
- **AGENTS.md and CLAUDE.md assume `bd` is already set up** because they target
  agents working in a configured environment. If you are a human contributor and
  those `bd prime` / `bd ready` commands aren't available, that's expected — you
  haven't opted in yet.

To opt in, install Beads and initialize it in your checkout:

```bash
# Install (see the Beads docs for other methods)
curl -sSL https://raw.githubusercontent.com/steveyegge/beads/main/scripts/install.sh | bash

# Initialize local issue tracking in your clone
bd init

# Load workflow context and find work
bd prime
bd ready
```

`bd prime` prints the Beads workflow context; the everyday command reference
and the session-close checklist are in the next section. (`.beads/` is
gitignored, so it holds no committed docs.)

### Beads command and session-close reference

This is the canonical command reference and session-completion checklist for
working this repo through Beads. AGENTS.md and CLAUDE.md point here instead of
duplicating it, so update this section (not those files) when the workflow
changes.

#### Quick reference

```bash
bd ready              # Find available work
bd show <id>          # View issue details
bd update <id> --claim  # Claim work
bd close <id>         # Complete work
```

#### Rules

- Use `bd` for ALL task tracking — do NOT use TodoWrite, TaskCreate, or markdown TODO lists
- Run `bd prime` for detailed command reference and session close protocol
- Use `bd remember` for persistent knowledge — do NOT use MEMORY.md files

#### Session completion

**When ending a work session**, you MUST complete ALL steps below. Work is NOT complete until `git push` succeeds.

**MANDATORY WORKFLOW:**

1. **File issues for remaining work** - Create issues for anything that needs follow-up
2. **Run quality gates** (if code changed) - Tests, linters, builds
3. **Update issue status** - Close finished work, update in-progress items
4. **PUSH TO REMOTE** - This is MANDATORY:
   ```bash
   git pull --rebase
   bd dolt push
   git push
   git status  # MUST show "up to date with origin"
   ```
5. **Clean up** - Clear stashes, prune remote branches
6. **Verify** - All changes committed AND pushed
7. **Hand off** - Provide context for next session

**CRITICAL RULES:**
- Work is NOT complete until `git push` succeeds
- NEVER stop before pushing - that leaves work stranded locally
- NEVER say "ready to push when you are" - YOU must push
- If push fails, resolve and retry until it succeeds

## Code Style

### General Guidelines

- Follow standard Go conventions and idioms
- Keep functions focused and concise
- Prefer clarity over cleverness

### Comments

Comments state the invariant or the reason the code is the way it is, not how
it used to behave. Do not retell past changes ("previously...", "used to...",
"after the X refactor..."); that story belongs in the commit message or the
bead. A bead id is welcome where it marks a regression test's origin or points
to the reasoning behind a non-obvious rule.

### Error Handling

Return `error` as the last return value and wrap errors with context:

```go
result, err := doSomething()
if err != nil {
    return fmt.Errorf("failed to do something: %w", err)
}
```

### Logging

Use `slog` for structured logging with context:

```go
slog.Info("processing request",
    "request_id", reqID,
    "template", templateName,
)
```

### Interfaces

Define interfaces in the consumer package, not the provider:

```go
// In the package that uses the interface
type TemplateReader interface {
    Read(path string) (*Template, error)
}
```

## Testing Requirements

### All Changes Need Tests

Every code change should include corresponding tests. We maintain a minimum 70% coverage threshold.

### Table-Driven Tests

Use table-driven tests with `t.Run()` subtests:

```go
func TestFoo(t *testing.T) {
    tests := []struct {
        name    string
        input   string
        want    string
        wantErr bool
    }{
        {
            name:  "valid input",
            input: "hello",
            want:  "HELLO",
        },
        {
            name:    "empty input",
            input:   "",
            wantErr: true,
        },
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            got, err := Foo(tt.input)
            if (err != nil) != tt.wantErr {
                t.Errorf("Foo() error = %v, wantErr %v", err, tt.wantErr)
                return
            }
            if got != tt.want {
                t.Errorf("Foo() = %v, want %v", got, tt.want)
            }
        })
    }
}
```

### Running Tests

```bash
# Run all tests
go test ./... -v

# Run with coverage
go test ./... -cover -coverprofile=coverage.out

# View coverage report
go tool cover -html=coverage.out

# Only what your change affects (changed packages and their importers, -short -race
# plus the integration tag); the push CI selects the same way, and the full suite
# runs nightly: make test-changed BASE=origin/main
make test-changed
```

### The Agent-Journey Check

How long and how heavy an agent's path to a rendered deck is, is tracked: `TestAgentJourneyMetrics` (in `cmd/json2pptx`, part of `go test ./...`) measures first-contact bytes, round-trips to a clean render, validate/render parity and whether every offered patch clears its finding, holds each to a threshold and compares the set with the last row of `tests/quality/journey/results.jsonl`. `TestAgentJourneyDelights` keeps what first-time agents said worked well.

If your change moves a number on purpose (a longer tool description, a new finding), record a row and commit it with the change:

```bash
JOURNEY_RECORD=1 go test -short ./cmd/json2pptx -run TestAgentJourneyMetrics
```

The harness the agents themselves run through (a stdio-MCP bridge and five persona briefs), what to record from a run, and how to add its row are in [tests/quality/journey/README.md](tests/quality/journey/README.md). Run it after a change to what agents read first (`get_started`, tool descriptions, finding messages).

## Adding a Template

Every file under `templates/*.pptx` MUST pass `json2pptx template-check` with **zero FAIL and zero WARN** before it ships. The gate is enforced by the corpus test `internal/template/conformance_corpus_test.go`, which runs as part of `go test ./...` (and therefore on every PR in CI).

Before adding or modifying a template, check [docs/TEMPLATE_ANALYSIS.md](docs/TEMPLATE_ANALYSIS.md) to see whether the file is **programmable** (regenerable from `cmd/mktemplate`) or **designer-owned** (must be repaired in place). Do NOT run `mktemplate` against a designer-owned template — it cannot reproduce embedded decorative assets, custom layout shapes, or intentional theme polarities.

### Where the gate runs

| Surface              | Command                                                                | When                                            |
|----------------------|------------------------------------------------------------------------|-------------------------------------------------|
| Local dev            | `make template-check`                                                  | On demand                                       |
| Pre-commit hook      | `scripts/git-hooks/pre-commit` (install via `make install-git-hooks`)  | On every commit that touches a template or the allow-list |
| Make CI pipeline     | `make ci`                                                              | Before pushing                                  |
| GitHub Actions       | `test` job (`go test ./...`) and `corpus-headless`                     | On every PR                                     |

All four use the same `internal/template.CheckConformance` API the `json2pptx template-check` CLI is built on, so results are byte-identical regardless of entry point.

To enable the pre-commit hook for your checkout, run once:

```bash
make install-git-hooks   # sets git config core.hooksPath = scripts/git-hooks
```

The hook only fires when a commit touches `templates/*.pptx` or `internal/template/testdata/conformance_allowlist.json`, so unrelated commits incur no cost.

### Checklist

1. Build the template (see `docs/TEMPLATE_SPEC.md` for the required layouts, placeholders, theme colors, and fonts).
2. Run the conformance check locally:

   ```bash
   json2pptx template-check templates/<your-template>.pptx
   ```

   Iterate until the output is `PASS` with zero `[WARN]` and zero `[FAIL]` lines.
3. Add the file under `templates/` and confirm the corpus gate passes:

   ```bash
   make template-check
   ```

   (equivalent to `go test ./internal/template/ -run TestConformanceCorpus -v`)
4. If you genuinely cannot reach a clean check today (e.g. a legacy designer template whose repair is tracked in a separate issue), add an entry to `internal/template/testdata/conformance_allowlist.json`:

   ```json
   {
     "template": "<filename>.pptx",
     "sha256": "<sha256 from `template-check --json`>",
     "tracking_issue": "<bd issue id>",
     "reason": "<one-sentence explanation of what's broken>"
   }
   ```

   The allow-list is keyed by sha256. As soon as the template is repaired its sha256 changes, the allow-list entry no longer matches, and the conformance gate is automatically re-engaged. The allow-list MUST shrink over time, not grow.

## Pull Request Process

### Refreshing template previews safely

Use `make template-previews` to refresh both local templates and portability
fixtures sequentially. Keep any ignored local template, including `p-style.pptx`,
in the local render inventory without adding it to Git. Refresh previews after
renderer or embedded-font changes as well as template changes, and verify their
source fingerprints and PNG hashes.

Do not run concurrent `go run ./cmd/templatepreviews` refreshes: preview files
are embedded in the executable, and compilation can race another refresh's
output replacement. If parallel rendering is necessary, build the preview
executable before either output directory is changed. Preserve failed-run logs
and wait for an active refresh to finish before retrying.

### Branch Naming

Use descriptive branch names:

- `feat/add-chart-animation` - New features
- `fix/text-overflow-bug` - Bug fixes
- `docs/update-api-docs` - Documentation
- `refactor/simplify-parser` - Code refactoring

### Commit Messages

Follow conventional commit format:

```
type: short description

Longer description if needed.

Beads: issue-id
```

Types:
- `feat`: New feature
- `fix`: Bug fix
- `docs`: Documentation
- `refactor`: Code refactoring
- `test`: Adding tests
- `chore`: Maintenance tasks

### Required Checks

Before submitting a PR, ensure:

1. **Build passes**: `go build ./...`
2. **Tests pass**: `go test ./... -v`
3. **Linter passes**: `make lint` — it installs and runs the exact golangci-lint version CI uses, read from `.golangci-version`, across both modules. Bump that one file to change both local and CI; a bare `golangci-lint` off PATH may be a different version, and versions disagree about real findings
4. **Formatting correct**: `gofmt -l .`

### Review Process

1. Create a pull request with a clear description
2. Link any related issues
3. Wait for CI checks to pass
4. Address review feedback
5. Maintainers will merge once approved

## Releasing

Releases are cut by a maintainer by pushing an annotated semver tag. Nothing
else publishes a release: `make release` / `make dist-*` only build archives
locally, and the Docker workflow publishes `:main` on every push to `main` but
`:X.Y.Z`, `:X.Y` and `:latest` only for a `v*` tag.

1. **Update `CHANGELOG.md`.** Rename `## [Unreleased]` to
   `## [X.Y.Z] - YYYY-MM-DD`, open a fresh empty `## [Unreleased]` above it,
   note the input schema version the release ships (the newest entry in
   `docs/SCHEMA_CHANGELOG.md`), and update the compare links at the bottom.
   Commit this on `main` and push it through CI.
2. **Check the tree.** On an up-to-date, clean `main`, run `make release-check`
   (fails on a dirty tree or an embedded template that is not tracked) and the
   pre-commit checklist in `CLAUDE.md` (`make lint`, tests in both modules).
3. **Tag and push.**

   ```bash
   git tag -a vX.Y.Z -m "json2pptx vX.Y.Z"
   git push origin vX.Y.Z
   ```

   `make` reads the version from `git describe --tags`, so binaries built from
   the tagged commit report `vX.Y.Z` instead of a bare commit SHA.
4. **Build the archives** from the tagged commit: `make dist-linux dist-windows`.
   Staging holds exactly the templates listed in `templates/embed.go`; the
   build fails if anything else (for example a local `p-style.pptx`) would ship.
5. **Publish.** Create a GitHub release for the tag with the CHANGELOG section as
   notes and attach `dist/*.tar.gz`. Confirm the Docker workflow pushed
   `ghcr.io/sebahrens/json2pptx:X.Y.Z` and `:latest`.

## Issue Reporting

### Bug Reports

When reporting bugs, include:

1. **Description**: Clear description of the issue
2. **Steps to reproduce**: Minimal steps to reproduce the bug
3. **Expected behavior**: What should happen
4. **Actual behavior**: What actually happens
5. **Environment**: Go version, OS, etc.

### Feature Requests

For feature requests, describe:

1. **Problem**: The problem you're trying to solve
2. **Proposed solution**: Your suggested approach
3. **Alternatives**: Other solutions you've considered
4. **Use cases**: How this feature would be used

## Project Structure

```
cmd/
  json2pptx/         # CLI tool (generate, serve, validate, mcp, skill-info)
  pptx2jpg/          # PPTX to image conversion
  debugcolors/       # Template color debugging
internal/            # Private packages
  api/               # HTTP handlers
  generator/         # PPTX file generation
  template/          # PPTX template analysis
  layout/            # Layout selection (heuristic scoring)
  types/             # Shared data types
  parser/            # Input parsing
  pipeline/          # Generation pipeline
  config/            # Configuration loading
  shapegrid/         # Shape grid engine
svggen/              # SVG chart and diagram generation (separate module)
specs/               # Design specifications
```

## Questions?

If you have questions about contributing, feel free to open an issue for discussion.
