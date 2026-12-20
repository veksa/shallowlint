# @veksa/shallowlint-kotlin

The Kotlin frontend of [shallowlint](https://github.com/veksa/shallowlint): a jar that reads the Kotlin of a
repository's Gradle projects with the Kotlin compiler's frontend and hands shallowlint its model. Install it next to
`shallowlint`, in the same version, and `npx shallowlint` checks Kotlin together with the other languages it reads (TypeScript,
Swift, Rust, C#, Go and Python):

```sh
npm install --save-dev shallowlint @veksa/shallowlint-kotlin
```

It needs Java 17 or later (`JAVA_HOME`, or `java` on `PATH`). See the [Kotlin section](https://github.com/veksa/shallowlint#kotlin)
of shallowlint's README.
