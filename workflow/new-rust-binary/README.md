# New Rust binary

Compile a single Cargo package whose binary target matches `package.name`.
The checkout must equal `source-sha` with no tracked mutations. `arch` must
match the native CPU. The action sets `NIRI_TONIC_RELEASE_VERSION` and writes
`<output>/<package.name>`. For `new-binary-archive`, use
`.build/binary/<arch>` relative to the application checkout as the output.
