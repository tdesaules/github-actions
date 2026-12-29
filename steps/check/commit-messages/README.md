# check-commit-messages

For a branch, supply `before` as the resolved base SHA (40 or 64 hex digits).
Validate each non-merge commit in `before..HEAD` against its own changed paths.
For a release, pass `tag` and check HEAD against the annotated version tag.
Fetch full history and tags before running the action.

Set `AGENTIC_PRODUCT` to `agentic-runtime` or `gondolin-image` for the
corresponding repository. Product changes use `runtime` or `guest`.
For portable sources use `SOURCE_COMPONENT` and `SOURCE_SCOPE` instead.
Markdown outside the documentation set is shipped product content.
For tag pushes the target must be an annotated changelog-only commit on
main with the preparation parent recorded in the annotation.

Require `type(scope): description` or `type(scope)!: description`, a blank
line and a nonempty explanatory body before trailers. A footer alone is not
a body. Reviewers assess whether the text explains the change. Use the exact
skill folder name for a single skill, `skills` for a coupled multi-skill edit,
or an allowed repository scope when no skill is touched. These ownership rules
are specific to `tdesaules/skills`; do not assume other projects use them.

Run `go test ./steps/check/commit-messages` at the catalog root.
