# Go formatting

Pass a nonempty JSON `files` array of workspace-relative Go sources. The
static entrypoint uses the builder's `go/format` and fails on unreadable,
invalid or unformatted input. It never writes the checkout. Run `gofmt -w`
locally to apply fixes. Go tests remain in the check job.
