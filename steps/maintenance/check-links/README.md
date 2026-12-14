# External link maintenance

Pass `files` as a JSON list of tracked Markdown files. The action runs Lychee
0.24.2 once for HTTP(S) links so requests share the same per-host limits.
The [defaults](lychee.toml) allow four concurrent requests, two retries and
one request every two seconds to `docs.vllm.ai`. Optionally pass `config`
to overlay a repository TOML file. Keep the offline lint configuration separate.

The GitHub summary lists up to 50 findings, prioritizing 404 and 410.
Upload `external-links.json` even on failure. `clean` and `findings` exit zero;
`tool_error` exits nonzero. Use step-level `continue-on-error` for maintenance.
Keep local links blocking in the normal lint workflow.

Run `go test ./steps/maintenance/check-links`. The bootstrap Dockerfile uses
the same checksum-verified static binaries as the catalog Containerfile.
