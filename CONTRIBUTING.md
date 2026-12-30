# Contributing to Windows Setup Doctor

Thanks for helping improve Windows Setup Doctor. Bug reports, new checks, documentation fixes and code changes are all welcome.

## Before you start

- Search the [open issues](https://github.com/uniqueopensource/windowssetupdoctor/issues) to see whether someone already reported the problem.
- Issues labelled [good first issue](https://github.com/uniqueopensource/windowssetupdoctor/labels/good%20first%20issue) are a good place to begin.
- If the tool missed or misreported a setup problem, a redacted report (`scan --format json --redact`) with your Windows, VS Code and tool versions is the most useful thing you can send. Please review it before sharing.
- Share ideas and results in [Discussions](https://github.com/uniqueopensource/windowssetupdoctor/discussions).

## Project layout

- `cmd/` and `internal/` hold the Go scanner and CLI.
- `extension/` is the VS Code extension.
- `desktop/` is the desktop interface.
- `packages/` holds the npm, PyPI and PowerShell adapters.
- `docs/distribution.md` covers releases and verification.

## Build and test

With Go and Node installed:

```powershell
go test ./...
go build -trimpath -o windowssetupdoctor.exe ./cmd/windows-setup-doctor
node --test extension/test/extension.test.js
```

A non-Windows build is useful for tests but is not a supported Windows diagnosis, so please test scanner changes on Windows when you can.

## Pull requests

- Keep each pull request focused on one change.
- Describe what changed and how you tested it.
- Keep the scanner read-only: no repairs, registry edits, network calls, telemetry or execution of project binaries.

## License

By contributing, you agree that your contributions are licensed under the [MIT License](LICENSE).
