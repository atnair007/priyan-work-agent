# Priyan Work Agent

[**Download the Windows x64 pilot**](https://github.com/atnair007/priyan-work-agent/releases/download/v0.1.0-pilot/Priyan_Work_Agent_v0.1.0_Windows_x64.zip) · [Release notes and SHA-256](https://github.com/atnair007/priyan-work-agent/releases/tag/v0.1.0-pilot)

A local-first Windows x64 workflow and voice agent **pilot**, built in Go.
Start with `Demo.cmd` in a Windows package, or run `go run . -demo` from
source. See [WORK-START.txt](WORK-START.txt) for the Malayalam quick start.

- Teach a synthetic task with a short local screen preview and narration.
- Review drafted steps, save a named skill with version history, and approve
  a dry run before creating a verified copy of the app's synthetic report.
- Select up to 10 local voice IDs, reuse existing ElevenLabs voices, and opt in
  before sending a new sample. Optional OpenAI chat and transcription work
  separately from the workflow.
- Suggest a demo recipe using a no-key local template, an installed local
  Ollama model, or optional Gemini/OpenAI APIs. External providers receive
  only user-confirmed inputs. Demo mode makes no provider calls.
- A token-scoped **loopback-only** API can queue the fixed demo task and query
  status. It cannot approve or run the job. The local user must approve it.
- The [sample skill](skills/sample-report-copy.json) is data, not a script.
  Import it through the Work page; nothing is executed automatically.

This preview does not operate arbitrary office files, Chrome logins, other
apps, remote computers or live workloads. Phone companions, remote
synchronization, macOS execution, provider sign-in and enterprise workflows
are not deployed. Do not expose its HTTP port. Do not commit staff recordings,
workflows, customer data, API keys or credentials.

## Build

Use a current Go toolchain. No third-party Go dependencies are required.

```sh
go test ./...
go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -o PriyanWork.exe .
```

Use the release ZIP for the Windows executable and its checksum. Preview
builds are not code-signed. Respect workplace application allowlists and
Windows security warnings. Provider access and costs are separate from the
free local demo.
