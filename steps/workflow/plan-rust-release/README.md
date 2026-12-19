# plan-rust-release

Plan source-bound Rust binary qualification and release. See `action.yml` for inputs and outputs.

On manual preparation without a reachable stable tag, git-cliff selects the first version from `[bump].initial_tag` in the consumer configuration. Later preparations follow the conventional-commit bump policy.
