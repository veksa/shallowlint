# @veksa/shallowlint-swift

The Swift frontend of [shallowlint](https://github.com/veksa/shallowlint): a macOS binary that reads the Swift of a
repository's Swift packages, Xcode projects and podspecs with swift-syntax and hands shallowlint its model. Install it
next to `shallowlint`, in the same version, and `npx shallowlint` checks Swift together with the other languages it reads
(TypeScript, Kotlin, Rust, C#, Go and Python):

```sh
npm install --save-dev shallowlint @veksa/shallowlint-swift
```

It installs only the binary of the machine's architecture (`@veksa/shallowlint-swift-darwin-arm64` or `-x64`); on
Linux and Windows it installs nothing and shallowlint skips Swift with a note. See the
[Swift section](https://github.com/veksa/shallowlint#swift) of shallowlint's README.
