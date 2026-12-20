# @veksa/shallowlint-csharp

The C# frontend of [shallowlint](https://github.com/veksa/shallowlint): a native binary that reads the C# of a
repository's .NET projects and Unity projects with Roslyn and hands shallowlint its model. Install it next to
`shallowlint`, in the same version, and `npx shallowlint` checks C# together with the other languages it reads
(TypeScript, Kotlin, Swift, Rust, Go and Python):

```sh
npm install --save-dev shallowlint @veksa/shallowlint-csharp
```

It needs no .NET SDK and no Unity: the binary is compiled ahead of time and carries the .NET reference assemblies it
binds against. It installs only the binary of the machine's platform (`@veksa/shallowlint-csharp-darwin-arm64`,
`-darwin-x64`, `-linux-arm64`, `-linux-x64` or `-win32-x64`); on another platform it installs nothing and shallowlint
skips C# with a note. See the [C# section](https://github.com/veksa/shallowlint#c) of shallowlint's README.

The binary contains Roslyn (Microsoft.CodeAnalysis, MIT, © .NET Foundation and Contributors) and the .NET runtime and
reference assemblies (MIT, © .NET Foundation and Contributors).
