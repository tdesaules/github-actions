# Reconcile the GitHub Release from verified Atomic publication evidence

Download `.build/atomic-publication.json` from the publication job and run
the evidence assembler before this action. Verify the current tag, workflow
run, qualification and both registry references before creating or reusing the
release. Upload and check the bytes under `release-assets/`. No registry writes.

See the [action interface](action.yml). Fedora supplies Git for history and ref verification. Replace source metadata after both native archives have been qualified and published.
