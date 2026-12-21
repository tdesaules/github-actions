# Native OCI qualification

`composites/catalog/oci` checks out the exact revision and invokes this
[job sequence](action.yml) for each selected platform. Local `uses:` paths
resolve against that checkout. Build, import, native tests, advisory reports
and final archive verification share one runner. Keep the final integrity
check and `tested` receipt in the same success scope as the functional tests.

## Adding a hosted scenario

1. Put literal `uses:` steps in `steps/<family>/<operation>/tests/action.yml`
   (see [Lychee](../../steps/lint/lychee/tests/action.yml)). Use the actual
   `./.candidate-actions/<family>/<operation>` for the candidate. Keep fixtures,
   expected failures, output assertions and absent-file checks in the suite.
   The common runtime check still applies to products without a hosted suite.
2. Declare only the inputs needed: `row` (planner JSON), `port` (job registry),
   `candidate-image` (imported reference on rebuild) or `rust-source-sha`.
   Step IDs are local to each composite. Forward outputs explicitly, as in
   [the shared Atomic fixture](protocol/action.yml).
3. Run `uv run scripts/catalog_topology.py native` from the repository root
   when adding, deleting or changing a suite's inputs. Commit the generated
   family routes under `tests/`. The routes use the actual image ID, including
   legacy lint names. No YAML is generated on the runner.
4. Run `go test ./shared/catalog -run NativeQualification` and
   `uv run --with PyYAML==6.0.3 python scripts/validate-actions.py`.
   Validate both platforms on GitHub before promotion.

The historical `templates/catalog/image.yml` remains a compatibility baseline
for coverage and older selectors. The renderer never copies its test job over
these suites. Internal test actions are not independent ORAS products.
