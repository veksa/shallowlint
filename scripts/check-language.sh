#!/usr/bin/env bash
# Checks one language through the CLI as its users get it: `scripts/check-language.sh rust`, after
# `go build -o dist/ ./cmd/shallowlint` and the build of its frontend, a binary in dist/<language>/<platform>-<arch>/
# (Kotlin's is the jar Gradle builds; Go has none). The model, a fixture that must fire and one that must not, and
# shallowlint's own code; then the model again with the frontend found in node_modules, as npm installs its packages.
set -euo pipefail

language="$1"
packages=("$language")
frontend=
case "$language" in
  go) packages=() ;;
  kotlin) frontend="$PWD/kotlin/build/libs/shallowlint-kotlin.jar" ;;
  *)
    platform="$(node -p 'process.platform + "-" + process.arch')"
    packages+=("$language-$platform")
    frontend="$PWD/dist/$language/$platform/shallowlint-$language"
    if [ -f "$frontend.exe" ]; then frontend="$frontend.exe"; fi
    ;;
esac
# The variable that names the frontend, and the marker of a project the fixture's model must have.
case "$language" in
  go) variable= marker=go.mod ;;
  kotlin) variable=SHALLOWLINT_KOTLIN_JAR marker=app/build.gradle.kts ;;
  swift) variable=SHALLOWLINT_SWIFT marker=kit/Package.swift ;;
  rust) variable=SHALLOWLINT_RUST marker=crates/core/Cargo.toml ;;
  csharp) variable=SHALLOWLINT_CSHARP marker=ProjectSettings/ProjectVersion.txt ;;
  *) echo "check-language: unknown language $language" >&2; exit 2 ;;
esac

reads() {
  local model
  model="$(dist/shallowlint model "$1" --no-cache)"
  echo "$model"
  grep -q "$marker" <<< "$model"
}

fixtures="test/fixtures/$language"
if [ -n "$variable" ]; then export "$variable=$frontend"; fi
reads "$fixtures/model"
code=0
dist/shallowlint check "$fixtures/field-leak/fires" --no-cache || code=$?
test "$code" = 1
dist/shallowlint check "$fixtures/field-leak/clean" --no-cache
dist/shallowlint --no-cache --format github

if [ -z "$variable" ]; then exit 0; fi
unset "$variable"
node scripts/npm-packages.mjs "$language"
installed="$(mktemp -d)"
trap 'rm -r "$installed"' EXIT
cp -r "$fixtures/model" "$installed/model"
mkdir -p "$installed/node_modules/@veksa"
for package in "${packages[@]}"; do
  cp -r "dist/npm/$package" "$installed/node_modules/@veksa/shallowlint-$package"
  npm pack --dry-run "./dist/npm/$package"
done
reads "$installed/model"
