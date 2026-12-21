# Prepare an agentic release

Use only from a parameterless manual workflow on main in `agentic-runtime`
or `gondolin-image`. Provide `app-id` and `private-key` from `BOT_APP_ID`
and `BOT_APP_PRIVATE_KEY`. The workflow token only needs contents read.

The planner reads `cliff.toml` from the exact dispatch revision. An unchanged
plan skips token creation. Otherwise the dedicated App atomically updates
main and creates the annotated tag. The tag push triggers development;
this job does not build or publish packages.
