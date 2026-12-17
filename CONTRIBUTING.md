# Contributing

## Development setup

1. Install Go 1.26+, Node.js 20+, Wails 2.13, and optionally Quarto, R, and Python. On Linux, also install GCC, GTK 3, and the WebKitGTK 4.1 development package.
2. Clone the repository.
3. Install frontend dependencies with `cd frontend && npm ci`.
4. Run `make test`.
5. Start the development app with `make dev`.

## Before opening a pull request

Run:

```bash
gofmt -w .
go test ./...
cd frontend && npm run build
```

For UI changes, also run the browser-based visual and accessibility checks:

```bash
cd frontend
npx playwright install chromium
npm run test:ui
```

`npm run test:ui` compares the six primary views with the baselines in
`frontend/tests/ui/__screenshots__` and runs axe accessibility checks against
them. After an intentional visual change, regenerate the baselines with
`npm run test:ui:update` and review the resulting images before committing.

On Linux with WebKitGTK 4.1, use `go test -tags webkit2_41 ./...`; `make test` selects this tag automatically.

Keep generated binaries, `frontend/dist`, DuckDB files, and report output out of commits. Explain workspace format changes and include a migration path when existing files are affected.
