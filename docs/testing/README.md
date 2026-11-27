# Testing

Tests describe **behavior**, not correctness. Name tests after the observable outcome.

| Change | Required |
|--------|----------|
| Pure logic in a Go package | Table-driven unit tests |
| HTTP / ingest / auth / pipeline surfaces | Unit tests and BDD under `tests/specs/` when Docker is available |
| Docs / AGENTS / comment-only | No tests |

Without Docker: run `go tool task test` (or package-scoped `go test`). Do not claim BDD passed if skipped.

Test naming: `Test<TypeOrFunc>_<Behavior>`.
