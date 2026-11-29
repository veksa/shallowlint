//! shallowlint's frontend for Rust: reads the Cargo packages of a repository with `syn` and prints their part of
//! shallowlint's model (external-frontend protocol v1). Names are resolved by the frontend itself, crate by crate,
//! without cargo, rustc or rust-analyzer; macros are not expanded.

pub mod body;
pub mod cargo;
pub mod emit;
pub mod json;
pub mod source;
pub mod tree;
pub mod types;

use std::path::Path;

use body::{Out, Walker};
use tree::World;

/// Reads the projects (package folders relative to the root) and their files, and resolves their references. With
/// `tests`, integration tests, examples, benches and build scripts are read too, as crates of their own.
pub fn analyze(root: &Path, projects: &[String], files: &[String], tests: bool) -> (World, Out) {
    let mut projects: Vec<String> = projects.to_vec();
    projects.sort();
    projects.dedup();
    let owner = |file: &str| -> Option<&String> {
        projects.iter().filter(|p| p.is_empty() || file.starts_with(&format!("{p}/"))).max_by_key(|p| p.len())
    };
    let listed: Vec<String> = files
        .iter()
        .filter(|f| f.ends_with(".rs"))
        .filter(|f| owner(f).map(|p| tests || !cargo::is_excluded(p, f)).unwrap_or(false))
        .cloned()
        .collect();
    let mut packages = vec![];
    let mut errors = vec![];
    for dir in &projects {
        match cargo::read_package(root, dir, &listed) {
            Ok(Some(mut p)) => {
                if !tests {
                    p.tests.clear();
                }
                packages.push(p)
            }
            Ok(None) => {}
            Err(e) => errors.push(format!("{e}; the package is left out")),
        }
    }
    let mut world = World::new(root, packages, &listed);
    world.diagnostics.extend(errors);
    let mut walker = Walker::new(&world);
    for (m, _) in world.modules() {
        walker.walk_module(m);
    }
    let out = walker.out;
    (world, out)
}
