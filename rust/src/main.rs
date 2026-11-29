use std::io::Read;
use std::path::PathBuf;
use std::process::ExitCode;
use std::time::Instant;

const USAGE: &str = "usage: shallowlint-rust --root <dir> --project <dir>... --files-from -\n\
  Prints the model of the Cargo packages in the given folders (relative to the root) as JSON on stdout.\n\
  --files-from -    the source files, relative to the root, one per line on stdin\n\
  --tests           also read integration tests, examples, benches and build scripts, as crates of their own\n\
  --measure <file>  also write resolved name pairs, item positions and walked ranges (for checking the resolver)";

fn main() -> ExitCode {
    let mut args = std::env::args().skip(1);
    let mut root: Option<PathBuf> = None;
    let mut projects = vec![];
    let mut files_from: Option<String> = None;
    let mut measure: Option<PathBuf> = None;
    let mut tests = false;
    while let Some(arg) = args.next() {
        let mut value = |name: &str| args.next().ok_or_else(|| format!("{name} needs a value"));
        let result = match arg.as_str() {
            "--root" => value("--root").map(|v| root = Some(PathBuf::from(v))),
            "--project" => value("--project").map(|v| projects.push(v.trim_end_matches('/').to_string())),
            "--files-from" => value("--files-from").map(|v| files_from = Some(v)),
            "--measure" => value("--measure").map(|v| measure = Some(PathBuf::from(v))),
            "--tests" => {
                tests = true;
                Ok(())
            }
            "--version" => {
                println!("{}", shallowlint_rust::emit::FRONTEND);
                return ExitCode::SUCCESS;
            }
            "-h" | "--help" => {
                println!("{USAGE}");
                return ExitCode::SUCCESS;
            }
            other => Err(format!("unknown argument {other}")),
        };
        if let Err(e) = result {
            eprintln!("shallowlint-rust: {e}\n{USAGE}");
            return ExitCode::from(2);
        }
    }
    let Some(root) = root else {
        eprintln!("shallowlint-rust: --root is required\n{USAGE}");
        return ExitCode::from(2);
    };
    let projects: Vec<String> = projects.into_iter().map(|p| if p == "." { String::new() } else { p }).collect();
    let files: Vec<String> = match files_from.as_deref() {
        Some("-") => {
            let mut text = String::new();
            if let Err(e) = std::io::stdin().read_to_string(&mut text) {
                eprintln!("shallowlint-rust: cannot read the file list: {e}");
                return ExitCode::from(2);
            }
            text.lines().map(|l| l.trim().replace('\\', "/")).filter(|l| !l.is_empty()).collect()
        }
        Some(path) => match std::fs::read_to_string(path) {
            Ok(text) => text.lines().map(|l| l.trim().replace('\\', "/")).filter(|l| !l.is_empty()).collect(),
            Err(e) => {
                eprintln!("shallowlint-rust: cannot read {path}: {e}");
                return ExitCode::from(2);
            }
        },
        None => {
            eprintln!("shallowlint-rust: --files-from is required\n{USAGE}");
            return ExitCode::from(2);
        }
    };
    let started = Instant::now();
    let (world, out) = shallowlint_rust::analyze(&root, &projects, &files, tests);
    let model = shallowlint_rust::emit::model(&world, &out);
    if let Some(path) = measure {
        if let Err(e) = std::fs::write(&path, shallowlint_rust::emit::measure(&world, &out)) {
            eprintln!("shallowlint-rust: cannot write {}: {e}", path.display());
        }
    }
    eprintln!(
        "shallowlint-rust: {} files, {} crates, {} references in {:?}; {} members resolved, {} on receivers of unknown type",
        world.files.len(),
        world.crates.len(),
        out.refs.len(),
        started.elapsed(),
        out.resolved_members,
        out.unknown_receivers
    );
    print!("{model}");
    ExitCode::SUCCESS
}
