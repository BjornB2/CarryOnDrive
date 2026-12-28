# Contributing to CarryOnDrive

Publication is still being prepared. CarryOnDrive’s own code uses GNU GPL version 3 only (`GPL-3.0-only`); see `LICENSE`. Submit only work you are entitled to contribute under those terms, and identify any separately licensed dependencies or assets. Discuss substantial code contributions with the maintainer before submitting them.

## Useful reports

Use a normal GitHub issue for non-sensitive bugs, documentation corrections, translation feedback or a proposed source. Include:

- CarryOnDrive version, operating system/architecture and browser.
- What you expected, what happened and concise reproduction steps.
- Whether the problem occurred offline, during download or after reconnecting a drive.
- A small public or synthetic example, where possible.

Remove personal files, conversation text, device keys, session URLs and access tokens. Follow [SECURITY.md](SECURITY.md) for suspected vulnerabilities.

## Working on the code

Keep changes focused and preserve existing library identities, source files and user choices. Do not silently migrate, delete or download content. Use a separate test library rather than a real user's drive.

The project uses Go, TypeScript, Preact and Vite. Consult `go.mod`, `package.json` and the lockfile for dependencies; the current development record uses Go 1.27.5 and Node 26.7.0. Typical checks are:

```sh
npm ci
npm run build
go test -count=1 -timeout 10m ./...
go vet ./...
```

Build frontend assets before Go: the launcher embeds `web/dist`. Use the module’s documented Go version with `GOTOOLCHAIN=local`, `GOTELEMETRY=off` and `CGO_ENABLED=0` for the established main-module baseline. Set these environment variables using your shell’s native syntax.

`./build` produces a local launcher. `./build --all` builds the platform launchers on macOS and requires its signing/universal-binary tools. A successful cross-build is not a hardware test. Public packaging must also be tested from a clean checkout.

Run relevant browser tests separately when they share Vite's cache. Default tests should use local fixtures; live-source reviews need explicit opt-in. Report simulated tests, actual source checks and physical hardware tests separately.

## Adding sources or translations

For a new download source, establish its publisher, reuse terms, scope, version and actual format. Read complete bounded responses, validate pagination/counts/geometry and measure the complete normalized output before publishing a size or hash. A sample hash or ETag is not a full content checksum. Do not embed third-party material in the repository or release just because it is publicly downloadable.

Preserve provenance and limitations in the UI. Do not label culverts as bridges, a partial inventory as national coverage, or source classes as unrelated navigation classes.

Translations must retain placeholders, numbers, technical identifiers and the meaning of warnings. Test narrow layouts and provide meaningful language review; do not claim native review that was not performed. Keep interface translations separate from original publications and AI-language capabilities.

## Pull requests

Explain the user-visible change, why it is needed, how it was tested and what remains untested. Include screenshots for relevant UI changes using synthetic/public data. Keep generated content, downloaded models, libraries, local configuration and secrets out of the patch. Record the licenses and attribution for any new dependency or asset.
