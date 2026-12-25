# Quiz Night

A portable quiz game in development. The first build opens an offline preview of the two board layouts. Switch rounds to preview the values.

## Run on Windows

Download the **QuizNight-windows-x64** artifact from a successful **Portable Windows build** in GitHub Actions. Extract the ZIP and copy `QuizNight.exe` to a USB drive. Double-click it on a Windows x64 computer. No separate server, Node or Go installation is needed.

Keep the console open while playing. If the browser doesn't open, visit the address printed in the console. Press Ctrl+C there to stop. This preview listens only on the local computer.

## Build on Linux

Use Node.js 24 or 26 with npm, Go 1.26 and GNU Make. From the repository root:

```sh
npm --prefix react-quiz ci
make build windows
```

If Go is installed with mise but isn't on PATH, replace the make command with `mise exec go@1.26 -- make build windows`.

- `make build` produces `bin/quiz-night` for the current Linux machine.
- `make windows` cross-compiles `bin/QuizNight.exe` for Windows x64.

Run `./bin/quiz-night` to open the preview. Use `-no-browser` to print the URL without opening it. Each build embeds the Vite output, so rebuild after UI changes. For live UI development use `npm --prefix react-quiz run dev`.

## Verify portability

Run `node scripts/smoke.mjs bin/quiz-night` on Linux. The check copies the binary to a temporary directory, launches it and fetches its HTML, JavaScript and CSS. GitHub Actions performs the same check on Windows before uploading the executable on pushes, pull requests and manual runs.
