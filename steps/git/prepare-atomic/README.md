# Prepare Atomic changelog and annotated tag on main

Requires a tracked changelog and an existing stable release. A no-bump dispatch writes nothing. The push uses a main lease and creates both refs atomically.

See the [action interface](action.yml). Fedora supplies Git for history and ref verification. Replace source metadata after both native archives have been qualified and published.
