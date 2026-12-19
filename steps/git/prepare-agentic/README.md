# Prepare agentic release

Use after `workflow/new-release-plan` on a clean full-history checkout.
Only a manual dispatch on main in `tdesaules-agentic/agentic-runtime` or
`tdesaules-agentic/gondolin-image` is accepted. Supply `app-token` from
the repository-scoped GitHub App. The plan must describe the dispatch SHA.

Creates only a changelog commit and an annotated stable tag in one atomic
push. Existing tags and stale plans fail. The tag workflow owns artifact
qualification and publication. Test with `go test ./steps/git/prepare-agentic`.
