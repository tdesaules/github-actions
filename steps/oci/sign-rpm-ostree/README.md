# Sign the Atomic index and its manifests for rpm-ostree

Run only as an advisory step after tag qualification. Use legacy recursive Cosign attachments in addition to the normal signature. The scratch runtime contains Cosign and its CA bundle.

See the [action interface](action.yml). Replace source metadata after both native archives have been qualified and published.
