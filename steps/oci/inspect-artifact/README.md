# oci-inspect-artifact

Resolve and verify skill OCI manifest identities. See [inputs and outputs](action.yml). Runs from the consumer checkout; invalid input or missing required evidence fails the action.

Run `go test ./steps/oci/inspect-artifact` at the catalog root.

With `AGENTIC_PRODUCT` and `QUALIFIED_DIGEST`, verify the current tag
run's KVM receipt and payload before resolving the repository package.
Only an authenticated manifest 404 permits a new upload. After publication,
set `REQUIRE_PUBLICATION=true` and `EXPECTED_REFERENCE` to reject a moved tag.
