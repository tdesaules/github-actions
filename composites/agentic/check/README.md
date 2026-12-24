# Agentic source checks

Run on pushes with contents read. Validate the commit range, annotated tag
and five-job product graph. Return `checks` for lint, `build` for native
qualification and `tag` for the validated release version (empty on branches).
Main and tags lint the full checkout. Product selection uses the net push diff;
tags and unavailable bases require a full build.
