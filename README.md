# Priyan Work Agent · v0.1.1 preview

[**Download v0.1.1 for Windows x64**](https://raw.githubusercontent.com/atnair007/priyan-work-agent/7f9f43c2bf3b66f4b14df1ad4909160ecb8e1f74/Priyan_Work_Agent_v0.1.1_Windows_x64.zip) · [SHA-256](https://raw.githubusercontent.com/atnair007/priyan-work-agent/7f9f43c2bf3b66f4b14df1ad4909160ecb8e1f74/Priyan_Work_Agent_v0.1.1_Windows_x64.zip.sha256)

A local-first Windows x64 workflow and voice agent **pilot**, built in Go.
Start with `Demo.cmd` in a Windows package, or run `go run . -demo` from
source. See [WORK-START.txt](WORK-START.txt) for the Malayalam quick start.

- Teach a synthetic task with a short local screen preview and narration.
- Explicitly choose **Copy demo report** or **Save bundled download sample**.
  The selected action is fixed; a template/model can only propose a verified
  filename. Review the steps, save a versioned skill, and separately approve
  a dry run before writing into a fresh temporary demo folder.
- Select up to 10 local voice IDs, reuse existing ElevenLabs voices, and opt in
  before sending a new sample. Optional OpenAI chat and transcription work
  separately from the workflow.
- Suggest a demo recipe using a no-key local template, an installed local
  Ollama model, or optional Gemini/OpenAI APIs. External providers receive
  only user-confirmed inputs. Demo mode makes no provider calls.
- A token-scoped **loopback-only** API can queue the two fixed demo actions and query
  status. It cannot approve or run the job. The local user must approve it.
- [Sample copy](skills/sample-report-copy.json) and [sample save](skills/sample-download-save.json)
  skills are data, not scripts. Import either through the Work page; no execution is automatic.
- “Save bundled download sample” writes fixed sample text already in the app.
  It does not download over the network or access your real Downloads folder.

This preview does not operate arbitrary office files, Chrome logins, other
apps, remote computers or live workloads. Phone companions, remote
synchronization, macOS execution, provider sign-in and enterprise workflows
are not deployed. Do not expose its HTTP port. Do not commit staff recordings,
workflows, customer data, API keys or credentials.

## Low-memory Ollama planner

The default is an already-installed `qwen3:1.7b` (the app does not pull models).
The CPU-only preset uses context 2,048, 2 threads, batch 128, at most 96 predicted
tokens, no GPU, and requests immediate unload (`keep_alive: 0`). Qwen3 thinking
is disabled. Use a short synthetic narration. For offline use, keep Ollama on
loopback and disable Ollama cloud features in Ollama itself. A custom installed
model ID uses the same conservative request settings, not a promise about its RAM.

**Mini benchmark (synthetic, prior Windows CPU-only pilot):** One 16 GiB machine
had 5.04 GiB free. Ollama reported allocating 1,604,017,192 bytes at context 2,048.
When the model was allowed to choose an action, only 4 of 6 samples passed: it
proposed rename on the Malayalam sample and delete on the Telugu sample.
With COPY supplied by the operator and only the filename extracted, 6 of 6
passed (English, Malayalam, Hindi, Tamil, Telugu and Kannada); no unintended
action was executed. The [synthetic regression inputs](testdata/planner_languages.json)
in this build check the local template and strict response-validation boundary;
they do not rerun the model.

This is a conservative profile **intended for modest-RAM machines**. That
single allocation figure isn't a system-memory total or a 4 GiB hard cap; the
v0.1.1 build was not run on an 8 GiB Windows PC. Available RAM, OS overhead and
other applications will affect latency and memory headroom. Avoid running
other memory-heavy software alongside inference on a small machine.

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
