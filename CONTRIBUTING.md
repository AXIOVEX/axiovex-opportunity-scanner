# Contributing

Thanks for working on the Axiovex Opportunity Scanner suite. This
is a small project with a strict working method; the rules below
keep it solid.

## Before you change anything

Read `AGENTS.md`. It carries the standing rules for this repo: the
spec-kit + AEE flow, test scoping, changelog discipline, semantic
versioning, and the credential hard rule. Contributions that skip
them will be sent back, however good the code is.

## The flow

1. **Spec first.** Behavior changes start in the owning spec under
   `specs/` (001 SAM.gov, 002 Michigan, 003 grants intelligence):
   amend `spec.md`, add or amend the claim and its falsifier in
   `claims.md`, and record the work in `tasks.md`. A change with
   no claim and no test is not done.
2. **Code.** Keep the module boundaries in `AGENTS.md`:
   `internal/samgov/transport.go` is the only file that touches the
   SAM.gov credential; each CLI calls the same `RunScan` as its MCP
   tool.
3. **Tests.** Run the tests scoped to your change (for most
   changes, the whole suite: it is small and fully mocked).

   ```bash
   go test ./...
   go vet ./...
   ```

   No test needs a network connection or a real API key. Never put
   a real key, or a value shaped like one, in a fixture.
4. **Changelog.** Add an entry under `## [Unreleased]` in
   `CHANGELOG.md` for every user-facing change, in the same commit.
5. **Pull request.** Use the pull request template. Name the spec
   claims your change touches and the test run that proves them.

## Setup

Go 1.25 or newer. From a checkout:

```bash
go build ./...
go test ./...
go build -o dist/samgov-scanner ./cmd/samgov-scanner
```

Running the SAM.gov server against the real API needs your own
SAM.gov API key in the `SAM_GOV_API_KEY` environment variable (see
the README's Credential section). The test suite never does. The
Michigan and grants servers need no credential.

## Reporting bugs

Use the bug report template. Include the tool or command, the
window and profile involved, and the error code if there is one.
Never include an API key in an issue, a log excerpt, or a
screenshot.
