//! Cargo packages read from their manifests, without running cargo: `cargo metadata` writes a Cargo.lock into the
//! repository when there is none, and resolving registries needs the network. The model needs only the package, its
//! targets (library and binaries) and which of its dependencies are packages of the same repository.

use std::collections::BTreeMap;
use std::path::Path;

use toml::Value;

pub struct Package {
    pub name: String,
    /// Folder relative to the root, "" for the root.
    pub dir: String,
    /// The manifest relative to the root.
    pub manifest: String,
    pub lib: Option<Target>,
    pub bins: Vec<Target>,
    /// Integration tests, examples and benches: crates of their own that use the library by its name, read only
    /// when the frontend reads tests.
    pub tests: Vec<Target>,
    pub deps: Vec<Dep>,
    /// `[dev-dependencies]`, which only the tests, examples and benches see.
    pub dev_deps: Vec<Dep>,
}

pub struct Target {
    /// The crate's name in code: `foo_bar` for the package `foo-bar`.
    pub name: String,
    /// The root file relative to the root.
    pub root: String,
}

pub struct Dep {
    /// The name code uses for the dependency: the key, renames included, with `-` as `_`.
    pub name: String,
    /// The package it names.
    pub package: String,
    /// The folder of a path dependency, relative to the root.
    pub path: Option<String>,
}

/// Files that are not the package's own code: integration tests, benches, examples, fuzz targets and the build script.
pub fn is_excluded(package_dir: &str, file: &str) -> bool {
    let rest = if package_dir.is_empty() {
        file
    } else {
        match file.strip_prefix(&format!("{package_dir}/")) {
            Some(r) => r,
            None => return true,
        }
    };
    rest == "build.rs"
        || ["tests/", "benches/", "examples/", "fuzz_targets/", "target/"].iter().any(|p| rest.starts_with(p))
}

/// Joins a relative path onto a folder and folds `.` and `..`, all relative to the root.
pub fn join(dir: &str, rel: &str) -> String {
    let mut parts: Vec<&str> = if dir.is_empty() { vec![] } else { dir.split('/').collect() };
    for part in rel.split('/') {
        match part {
            "" | "." => {}
            ".." => {
                parts.pop();
            }
            p => parts.push(p),
        }
    }
    parts.join("/")
}

pub fn parent(dir: &str) -> Option<String> {
    if dir.is_empty() {
        return None;
    }
    Some(dir.rfind('/').map(|i| dir[..i].to_string()).unwrap_or_default())
}

fn read(root: &Path, rel: &str) -> Option<Value> {
    let text = std::fs::read_to_string(root.join(rel)).ok()?;
    text.parse::<Value>().ok()
}

fn manifest_of(dir: &str) -> String {
    join(dir, "Cargo.toml")
}

/// The `[workspace]` manifest above a package, within the root: it lends `workspace = true` dependencies.
fn workspace_of(root: &Path, dir: &str) -> Option<(String, Value)> {
    let mut current = Some(dir.to_string());
    while let Some(folder) = current {
        let manifest = manifest_of(&folder);
        if let Some(value) = read(root, &manifest) {
            if value.get("workspace").is_some() {
                return Some((folder, value));
            }
        }
        current = parent(&folder);
    }
    None
}

/// Reads the package of a folder: None for a virtual workspace manifest or one cargo could not read.
pub fn read_package(root: &Path, dir: &str, files: &[String]) -> Result<Option<Package>, String> {
    let manifest = manifest_of(dir);
    let text = std::fs::read_to_string(root.join(&manifest)).map_err(|e| format!("{manifest}: {e}"))?;
    let value: Value = text.parse().map_err(|e: toml::de::Error| format!("{manifest}: {}", e.message()))?;
    let Some(package) = value.get("package") else { return Ok(None) };
    let Some(name) = package.get("name").and_then(Value::as_str) else { return Ok(None) };
    let exists = |rel: &str| files.iter().any(|f| f == rel);
    let crate_name = name.replace('-', "_");

    let lib_table = value.get("lib");
    let lib_root = lib_table
        .and_then(|l| l.get("path"))
        .and_then(Value::as_str)
        .map(|p| join(dir, p))
        .unwrap_or_else(|| join(dir, "src/lib.rs"));
    let lib = exists(&lib_root).then(|| Target {
        name: lib_table
            .and_then(|l| l.get("name"))
            .and_then(Value::as_str)
            .map(|n| n.replace('-', "_"))
            .unwrap_or_else(|| crate_name.clone()),
        root: lib_root,
    });

    let mut bins: Vec<Target> = vec![];
    let add_bin = |name: String, root: String, bins: &mut Vec<Target>| {
        if exists(&root) && !bins.iter().any(|b| b.root == root) {
            bins.push(Target { name: name.replace('-', "_"), root });
        }
    };
    if let Some(list) = value.get("bin").and_then(Value::as_array) {
        for bin in list {
            let Some(bin_name) = bin.get("name").and_then(Value::as_str) else { continue };
            let root = match bin.get("path").and_then(Value::as_str) {
                Some(p) => join(dir, p),
                None if bin_name == name => join(dir, "src/main.rs"),
                None => {
                    let single = join(dir, &format!("src/bin/{bin_name}.rs"));
                    if exists(&single) {
                        single
                    } else {
                        join(dir, &format!("src/bin/{bin_name}/main.rs"))
                    }
                }
            };
            add_bin(bin_name.to_string(), root, &mut bins);
        }
    }
    let autobins = package.get("autobins").and_then(Value::as_bool).unwrap_or(true);
    if autobins {
        add_bin(name.to_string(), join(dir, "src/main.rs"), &mut bins);
        let prefix = join(dir, "src/bin") + "/";
        let mut found: Vec<(String, String)> = vec![];
        for file in files {
            let Some(rest) = file.strip_prefix(&prefix) else { continue };
            match rest.split('/').collect::<Vec<_>>()[..] {
                [single] if single.ends_with(".rs") => {
                    found.push((single.trim_end_matches(".rs").to_string(), file.clone()))
                }
                [folder, "main.rs"] => found.push((folder.to_string(), file.clone())),
                _ => {}
            }
        }
        found.sort();
        for (bin_name, root) in found {
            add_bin(bin_name, root, &mut bins);
        }
    }

    // Tests, examples and benches: the manifest's `[[test]]`, `[[example]]` and `[[bench]]` with a path, then the
    // files cargo finds by itself: `tests/x.rs` and `tests/x/main.rs`, the same for examples and benches.
    let mut tests: Vec<Target> = vec![];
    for (table, folder) in [("test", "tests"), ("example", "examples"), ("bench", "benches")] {
        if let Some(list) = value.get(table).and_then(Value::as_array) {
            for target in list {
                let Some(target_name) = target.get("name").and_then(Value::as_str) else { continue };
                if let Some(p) = target.get("path").and_then(Value::as_str) {
                    add_bin(target_name.to_string(), join(dir, p), &mut tests);
                }
            }
        }
        let prefix = join(dir, folder) + "/";
        let mut found: Vec<(String, String)> = vec![];
        for file in files {
            let Some(rest) = file.strip_prefix(&prefix) else { continue };
            match rest.split('/').collect::<Vec<_>>()[..] {
                [single] if single.ends_with(".rs") => {
                    found.push((single.trim_end_matches(".rs").to_string(), file.clone()))
                }
                [folder, "main.rs"] => found.push((folder.to_string(), file.clone())),
                _ => {}
            }
        }
        found.sort();
        for (target_name, root) in found {
            add_bin(target_name, root, &mut tests);
        }
    }

    let workspace = workspace_of(root, dir);
    let deps = dependencies(&value, &workspace, dir, "dependencies");
    let dev_deps = dependencies(&value, &workspace, dir, "dev-dependencies");
    Ok(Some(Package { name: name.to_string(), dir: dir.to_string(), manifest, lib, bins, tests, deps, dev_deps }))
}

/// The dependencies of one table (`dependencies`, `dev-dependencies`), the platform-specific ones included.
fn dependencies(value: &Value, workspace: &Option<(String, Value)>, dir: &str, key: &str) -> Vec<Dep> {
    let mut deps = vec![];
    let mut tables: Vec<&Value> = vec![];
    if let Some(t) = value.get(key) {
        tables.push(t);
    }
    if let Some(targets) = value.get("target").and_then(Value::as_table) {
        for (_, target) in targets {
            if let Some(t) = target.get(key) {
                tables.push(t);
            }
        }
    }
    let mut seen = BTreeMap::new();
    for table in tables {
        let Some(table) = table.as_table() else { continue };
        for (key, spec) in table {
            if seen.contains_key(key) {
                continue;
            }
            seen.insert(key.clone(), ());
            let mut package_name = spec.get("package").and_then(Value::as_str).unwrap_or(key).to_string();
            let mut path = spec.get("path").and_then(Value::as_str).map(|p| join(dir, p));
            if spec.get("workspace").and_then(Value::as_bool) == Some(true) {
                if let Some((ws_dir, ws)) = workspace {
                    let inherited = ws.get("workspace").and_then(|w| w.get("dependencies")).and_then(|d| d.get(key));
                    if let Some(inherited) = inherited {
                        if let Some(p) = inherited.get("package").and_then(Value::as_str) {
                            package_name = p.to_string();
                        }
                        if let Some(p) = inherited.get("path").and_then(Value::as_str) {
                            path = Some(join(ws_dir, p));
                        }
                    }
                }
            }
            deps.push(Dep { name: key.replace('-', "_"), package: package_name, path });
        }
    }
    deps
}
