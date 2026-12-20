# @veksa/shallowlint-rust

The Rust frontend of [shallowlint](https://github.com/veksa/shallowlint): a native binary that reads the Rust of a
repository's Cargo packages with syn and hands shallowlint its model. Install it next to `shallowlint`, in the same
version, and `npx shallowlint` checks Rust together with the other languages it reads (TypeScript, Kotlin,
Swift, C#, Go and Python):

```sh
npm install --save-dev shallowlint @veksa/shallowlint-rust
```

It installs only the binary of the machine's platform (`@veksa/shallowlint-rust-darwin-arm64`, `-darwin-x64`,
`-linux-arm64`, `-linux-x64` or `-win32-x64`); on another platform it installs nothing and shallowlint skips Rust with
a note. See the [Rust section](https://github.com/veksa/shallowlint#rust) of
shallowlint's README.
