//! Golden models: each case under test/fixtures/rust — `model` and every `<rule>/<side>` — is read and its model
//! compared with `<case>.golden.json` beside it. The Go rule tests read the same files. To record them again:
//! `SHALLOWLINT_UPDATE=1 cargo test`.

use std::fs;
use std::path::{Path, PathBuf};

fn fixtures() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../test/fixtures/rust")
}

fn subfolders(dir: &Path) -> Vec<PathBuf> {
    let mut list: Vec<PathBuf> = fs::read_dir(dir)
        .unwrap()
        .filter_map(|e| e.ok())
        .map(|e| e.path())
        .filter(|p| p.is_dir() && !p.file_name().unwrap().to_string_lossy().starts_with('.'))
        .collect();
    list.sort();
    list
}

/// `model`, a workspace of several packages, and each `<rule>/<side>` that is a crate: a rule's case with no
/// `Cargo.toml` (duplicate-code, whose scan reads the files and not the model) has no golden model.
fn cases() -> Vec<PathBuf> {
    let mut all = vec![];
    for child in subfolders(&fixtures()) {
        if child.file_name().unwrap() == "model" {
            all.push(child);
        } else {
            all.extend(subfolders(&child).into_iter().filter(|case| case.join("Cargo.toml").exists()));
        }
    }
    all
}

/// Files relative to the case, as git lists them: every file but build output.
fn files(case: &Path) -> Vec<String> {
    let mut found = vec![];
    let mut pending = vec![case.to_path_buf()];
    while let Some(dir) = pending.pop() {
        for entry in fs::read_dir(&dir).unwrap().filter_map(|e| e.ok()) {
            let path = entry.path();
            if path.is_dir() {
                if path.file_name().unwrap() != "target" {
                    pending.push(path);
                }
            } else {
                found.push(path.strip_prefix(case).unwrap().to_string_lossy().replace('\\', "/"));
            }
        }
    }
    found.sort();
    found
}

/// The projects as shallowlint finds them: folders with a Cargo.toml that own a source file.
fn projects(files: &[String]) -> Vec<String> {
    let dirs: Vec<String> = files
        .iter()
        .filter_map(|f| f.strip_suffix("Cargo.toml"))
        .map(|d| d.trim_end_matches('/').to_string())
        .collect();
    let mut owned: Vec<String> = files
        .iter()
        .filter(|f| f.ends_with(".rs"))
        .filter_map(|f| dirs.iter().filter(|d| d.is_empty() || f.starts_with(&format!("{d}/"))).max_by_key(|d| d.len()))
        .cloned()
        .collect();
    owned.sort();
    owned.dedup();
    owned
}

/// The model of a case, with the frontend's version written as 0.0.0: a release bumps the version, not the goldens.
fn model(case: &Path) -> String {
    let files = files(case);
    let (world, out) = shallowlint_rust::analyze(case, &projects(&files), &files, true);
    shallowlint_rust::emit::model(&world, &out).replacen(shallowlint_rust::emit::FRONTEND, "shallowlint-rust 0.0.0", 1)
}

#[test]
fn models_match_the_golden_files() {
    let update = !std::env::var("SHALLOWLINT_UPDATE").unwrap_or_default().is_empty();
    let all = cases();
    assert!(all.len() >= 7, "found {} cases under {}", all.len(), fixtures().display());
    let mut failed = vec![];
    for case in all {
        let output = model(&case) + "\n";
        let golden = case.with_file_name(format!("{}.golden.json", case.file_name().unwrap().to_string_lossy()));
        if update {
            fs::write(&golden, &output).unwrap();
            continue;
        }
        match fs::read_to_string(&golden) {
            Ok(expected) if expected == output => {}
            Ok(_) => failed.push(case.strip_prefix(fixtures()).unwrap().display().to_string()),
            Err(_) => failed.push(format!("no golden file {}", golden.display())),
        }
    }
    assert!(
        failed.is_empty(),
        "models differ from the golden files; record with SHALLOWLINT_UPDATE=1 and review the diff: {failed:?}"
    );
}

#[test]
fn the_output_is_the_same_on_every_run() {
    let case = fixtures().join("model");
    assert_eq!(model(&case), model(&case));
}

#[test]
fn cfg_test_code_is_left_out_and_test_crates_are_read_with_their_tests() {
    let output = model(&fixtures().join("model"));
    assert!(!output.contains("\"limit\""), "cfg(test) code is in the model");
    for present in ["tests/api.rs", "benches/speed.rs", "build.rs\""] {
        assert!(output.contains(present), "{present} is not in the model");
    }
    // The integration test's call through the library's name is a reference from the test file.
    assert!(output.contains("\"file\":\"crates/core/tests/api.rs\""), "no reference from the integration test");
    let files = files(&fixtures().join("model"));
    let case = fixtures().join("model");
    let (world, out) = shallowlint_rust::analyze(&case, &projects(&files), &files, false);
    let without = shallowlint_rust::emit::model(&world, &out);
    assert!(!without.contains("tests/api.rs"), "tests are read without --tests");
}
