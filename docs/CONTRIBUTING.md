# Contributing to Kestrel

1. Fork the repository and create a feature branch from `main`.
2. Ensure Go code passes `go vet ./...` and `go test ./...` (with `-race` on Linux/macOS).
3. Ensure frontend code passes `npm run typecheck`, `npm run lint`, `npm run test`, and `npm run build`.
4. Keep functions small, avoid duplicating business logic, and add unit tests for any state-machine, DAG, or scheduling changes.
5. Open a pull request with a clear summary of changes and test results.
