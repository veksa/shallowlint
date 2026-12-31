//! The crates of a repository as rustc sees their names: the module tree followed from each crate root through
//! `mod` declarations, the items each module declares, `use` imports resolved to a fixpoint, and the `impl` blocks
//! attached to the types they implement. Configuration is ignored on purpose: `#[cfg(windows)]` code is read on
//! macOS too, and same-named variants of an item are all kept. Only `#[cfg(test)]` code is left out.

use std::collections::{HashMap, HashSet};
use std::path::{Path, PathBuf};

use proc_macro2::{TokenStream, TokenTree};
use syn::punctuated::Punctuated;
use syn::spanned::Spanned;
use syn::{Attribute, Fields, ImplItem, Item, ItemImpl, TraitItem, UseTree, Visibility};

use crate::cargo::{self, Package};
use crate::source::SourceFile;

pub type FileId = usize;
pub type ModId = usize;
pub type DefId = usize;
pub type CrateId = usize;

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Ns {
    Type,
    Value,
}

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Kind {
    Mod,
    Struct,
    Enum,
    Union,
    Trait,
    Alias,
    Fn,
    Const,
    Static,
    Variant,
    Field,
    Method,
    AssocConst,
}

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Vis {
    Private,
    Internal,
    Public,
}

#[derive(Clone, Copy)]
pub enum Src {
    None,
    Item(&'static Item),
    Variant(&'static syn::Variant),
    Field(&'static syn::Field),
    ImplFn(&'static syn::ImplItemFn, &'static ItemImpl),
    TraitFn(&'static syn::TraitItemFn, &'static syn::ItemTrait),
    ImplConst(&'static syn::ImplItemConst, &'static ItemImpl),
    TraitConst(&'static syn::TraitItemConst, &'static syn::ItemTrait),
}

pub struct Def {
    pub kind: Kind,
    pub name: String,
    /// The module whose names the item's code resolves against.
    pub module: ModId,
    pub file: FileId,
    /// Byte offset of the name in the file.
    pub at: usize,
    pub vis: Vis,
    pub parent: Option<DefId>,
    pub src: Src,
    /// The model key, for an item the model holds.
    pub key: Option<String>,
    /// The module a `mod` item names.
    pub target: Option<ModId>,
}

pub struct Module {
    pub krate: CrateId,
    pub parent: Option<ModId>,
    pub file: FileId,
    /// The folder the files of child modules are found in.
    pub dir: String,
    pub items: Vec<(FileId, &'static Item)>,
    pub types: HashMap<String, Vec<DefId>>,
    pub values: HashMap<String, Vec<DefId>>,
    /// Modules and enums whose names a `use …::*` brings in.
    pub globs: Vec<DefId>,
    /// A `#[cfg(test)]` module written in its parent's file, or one inside it: its code is walked for the uses it
    /// makes, marked as test uses, and declares nothing in the model.
    pub test: bool,
}

pub enum Extern {
    Local(CrateId),
    External(String),
}

pub struct Crate {
    pub name: String,
    pub package: usize,
    pub root: ModId,
    pub externs: HashMap<String, Extern>,
    /// An integration test, example, bench or build script: built for tests, so its `#[cfg(test)]` code and its
    /// `#[test]` functions are its own code.
    pub test: bool,
}

/// What a type declares and what its impl blocks add.
#[derive(Default)]
pub struct TypeInfo {
    pub fields: Vec<DefId>,
    pub variants: Vec<DefId>,
    /// Methods and associated constants of inherent impls, or a trait's own.
    pub assoc: HashMap<String, Vec<DefId>>,
    /// Methods and constants of trait impls for the type.
    pub trait_assoc: HashMap<String, Vec<DefId>>,
    /// Traits of the repository the type implements; for a trait, its supertraits.
    pub traits: Vec<DefId>,
    /// Methods with a `self` receiver in inherent impls.
    pub self_methods: usize,
    /// Implements a trait that is behaviour rather than a value's plumbing (Display, From, Serialize…).
    pub behaviour_trait: bool,
    pub error: bool,
    /// Every trait the type implements, the standard library's and crates' too; for a trait, its supertraits: paths
    /// as written, without generic arguments.
    pub supertypes: Vec<String>,
}

pub struct UseEntry {
    pub module: ModId,
    pub file: FileId,
    pub path: Vec<(String, usize)>,
    pub leading: bool,
    /// The name it binds; None for a glob.
    pub alias: Option<(String, usize)>,
    pub public: bool,
    pub line: usize,
    pub done: bool,
}

pub struct ImplInfo {
    pub module: ModId,
    pub file: FileId,
    pub item: &'static ItemImpl,
    /// The type it is for, when it is a type of the repository.
    pub target: Option<DefId>,
    pub trait_def: Option<DefId>,
    pub trait_name: Option<String>,
    pub emit: bool,
}

pub struct World {
    pub root: PathBuf,
    pub files: Vec<&'static SourceFile>,
    pub file_ids: HashMap<String, FileId>,
    /// The crate whose walk emits a file's items: a file reached from two crate roots is read once.
    pub file_owner: Vec<Option<CrateId>>,
    pub listed: HashSet<String>,
    pub packages: Vec<Package>,
    pub file_package: HashMap<FileId, usize>,
    pub crates: Vec<Crate>,
    mods: Vec<Module>,
    defs: Vec<Def>,
    types: HashMap<DefId, TypeInfo>,
    pub uses: Vec<UseEntry>,
    pub impls: Vec<ImplInfo>,
    pub diagnostics: Vec<String>,
    /// Files only `#[cfg(test)] mod` declarations reach.
    pub test_files: HashSet<String>,
    /// The macros each `macro_rules!` of the repository calls, by its name.
    macros: HashMap<String, HashSet<String>>,
    pub stats: Stats,
}

#[derive(Default)]
pub struct Stats {
    pub item_macros: usize,
    pub out_dir_includes: usize,
    pub generated_files: Vec<String>,
}

pub const STD_CRATES: &[&str] = &["std", "core", "alloc"];

/// Macros that take a format string: those of std, of the loggers (`log`, `tracing`) and of the error crates.
const FORMAT_MACROS: &[&str] = &[
    "format",
    "format_args",
    "print",
    "println",
    "eprint",
    "eprintln",
    "write",
    "writeln",
    "panic",
    "todo",
    "unimplemented",
    "unreachable",
    "assert",
    "assert_eq",
    "assert_ne",
    "debug_assert",
    "debug_assert_eq",
    "debug_assert_ne",
    "trace",
    "debug",
    "info",
    "warn",
    "error",
    "log",
    "event",
    "anyhow",
    "bail",
    "ensure",
    "eyre",
];

/// Traits a plain value implements without becoming an object with behaviour.
const VALUE_TRAITS: &[&str] = &[
    "Default",
    "Display",
    "Debug",
    "Clone",
    "Copy",
    "PartialEq",
    "Eq",
    "PartialOrd",
    "Ord",
    "Hash",
    "From",
    "Into",
    "TryFrom",
    "TryInto",
    "FromStr",
    "AsRef",
    "AsMut",
    "Borrow",
    "Serialize",
    "Deserialize",
    "Error",
    "ToString",
    "Send",
    "Sync",
    "Unpin",
    "FromIterator",
    "IntoIterator",
    "Sum",
    "Product",
    "Add",
    "Sub",
    "Mul",
    "Div",
    "Neg",
    "Not",
    "Rem",
    "BitAnd",
    "BitOr",
    "BitXor",
    "AddAssign",
    "SubAssign",
    "MulAssign",
    "DivAssign",
    "Index",
];

/// Attributes that are not decorators: compiler built-ins and derive helpers.
const NOT_DECORATORS: &[&str] = &[
    "doc",
    "cfg",
    "cfg_attr",
    "allow",
    "warn",
    "deny",
    "forbid",
    "expect",
    "inline",
    "must_use",
    "derive",
    "repr",
    "non_exhaustive",
    "deprecated",
    "path",
    "macro_export",
    "macro_use",
    "test",
    "ignore",
    "should_panic",
    "automatically_derived",
    "no_mangle",
    "unsafe",
    "export_name",
    "link",
    "link_name",
    "link_section",
    "used",
    "track_caller",
    "cold",
    "target_feature",
    "rustfmt",
    "clippy",
    "diagnostic",
    "serde",
    "error",
    "from",
    "source",
    "backtrace",
    "prost",
    "default",
    "strum",
    "doc_cfg",
    "rustversion",
    "allow_internal_unstable",
    "no_std",
    "recursion_limit",
    "global_allocator",
    "panic_handler",
    "naked",
    "optimize",
    "coverage",
    "debugger_visualizer",
    "collapse_debuginfo",
    "instruction_set",
    "windows_subsystem",
    "crate_type",
    "crate_name",
    "feature",
    "no_main",
    "type_length_limit",
    "non_snake_case",
];

pub fn last_ident(path: &syn::Path) -> String {
    path.segments.last().map(|s| s.ident.to_string()).unwrap_or_default()
}

/// `#[cfg(test)]` or `#[cfg(all(test, …))]`: code compiled only for tests.
pub fn is_cfg_test(attrs: &[Attribute]) -> bool {
    fn test_only(tokens: TokenStream) -> bool {
        let trees: Vec<TokenTree> = tokens.into_iter().collect();
        let mut i = 0;
        while i < trees.len() {
            if let TokenTree::Ident(ident) = &trees[i] {
                let name = ident.to_string();
                let group = match trees.get(i + 1) {
                    Some(TokenTree::Group(g)) => Some(g.stream()),
                    _ => None,
                };
                if name == "test" && group.is_none() {
                    return true;
                }
                if name == "all" {
                    if let Some(g) = group {
                        if test_only(g) {
                            return true;
                        }
                    }
                }
            }
            i += 1;
        }
        false
    }
    attrs.iter().any(|a| {
        a.path().is_ident("cfg")
            && match &a.meta {
                syn::Meta::List(list) => {
                    let trees: Vec<TokenTree> = list.tokens.clone().into_iter().collect();
                    match trees.first() {
                        Some(TokenTree::Ident(i)) if i == "test" => trees.len() == 1,
                        Some(TokenTree::Ident(i)) if i == "all" => test_only(list.tokens.clone()),
                        _ => false,
                    }
                }
                _ => false,
            }
    })
}

pub fn is_test_fn(attrs: &[Attribute]) -> bool {
    attrs.iter().any(|a| {
        let name = last_ident(a.path());
        (name == "test" || name == "bench") && !a.path().is_ident("cfg")
    })
}

pub fn derives(attrs: &[Attribute]) -> Vec<String> {
    let mut out = vec![];
    for a in attrs {
        if a.path().is_ident("derive") {
            if let Ok(paths) = a.parse_args_with(Punctuated::<syn::Path, syn::Token![,]>::parse_terminated) {
                out.extend(paths.iter().map(last_ident));
            }
        }
    }
    out
}

/// Derives and attribute macros, by their last name: `#[derive(Serialize)]` is `Serialize`, `#[tauri::command]`
/// is `command`.
pub fn decorators(attrs: &[Attribute]) -> Vec<String> {
    let mut out = derives(attrs);
    for a in attrs {
        let path = a.path();
        let first = path.segments.first().map(|s| s.ident.to_string()).unwrap_or_default();
        if NOT_DECORATORS.contains(&first.as_str()) {
            continue;
        }
        let name = last_ident(path);
        if !out.contains(&name) {
            out.push(name);
        }
    }
    out
}

pub fn vis_of(vis: &Visibility) -> Vis {
    match vis {
        Visibility::Public(_) => Vis::Public,
        Visibility::Restricted(r) if r.path.is_ident("self") => Vis::Private,
        Visibility::Restricted(_) => Vis::Internal,
        Visibility::Inherited => Vis::Private,
    }
}

fn path_attr(attrs: &[Attribute]) -> Option<String> {
    attrs.iter().find_map(|a| match &a.meta {
        syn::Meta::NameValue(nv) if nv.path.is_ident("path") => match &nv.value {
            syn::Expr::Lit(syn::ExprLit { lit: syn::Lit::Str(s), .. }) => Some(s.value()),
            _ => None,
        },
        _ => None,
    })
}

fn dir_of(file: &str) -> String {
    cargo::parent(file).unwrap_or_default()
}

/// A file's module: its path without `.rs`; `lib.rs`, `main.rs` and `mod.rs` stand for their folder, so `foo.rs`
/// and `foo/mod.rs` are both `foo`, and `foo.rs` is one module with the folder `foo/` below it.
pub fn module_of(file: &str) -> String {
    let stem = file.strip_suffix(".rs").unwrap_or(file);
    let (folder, name) = match stem.rfind('/') {
        Some(i) => (&stem[..i], &stem[i + 1..]),
        None => ("", stem),
    };
    if name == "mod" || name == "lib" || name == "main" {
        folder.to_string()
    } else {
        stem.to_string()
    }
}

/// Folder that a non-inline module's child files are in.
fn child_dir(file: &str) -> String {
    let stem = file.strip_suffix(".rs").unwrap_or(file);
    let name = stem.rsplit('/').next().unwrap_or(stem);
    if name == "mod" || name == "lib" || name == "main" {
        dir_of(file)
    } else {
        stem.to_string()
    }
}

impl World {
    pub fn new(root: &Path, packages: Vec<Package>, listed: &[String]) -> World {
        let mut w = World {
            root: root.to_path_buf(),
            files: vec![],
            file_ids: HashMap::new(),
            file_owner: vec![],
            listed: listed.iter().cloned().collect(),
            packages,
            file_package: HashMap::new(),
            crates: vec![],
            mods: vec![],
            defs: vec![],
            types: HashMap::new(),
            uses: vec![],
            impls: vec![],
            diagnostics: vec![],
            test_files: HashSet::new(),
            macros: HashMap::new(),
            stats: Stats::default(),
        };
        w.load_crates(listed);
        w.collect();
        w.resolve_uses();
        w.attach_impls();
        w
    }

    pub fn file(&self, id: FileId) -> &'static SourceFile {
        self.files[id]
    }

    pub fn module(&self, id: ModId) -> &Module {
        &self.mods[id]
    }

    /// Every module, by id.
    pub fn modules(&self) -> impl Iterator<Item = (ModId, &Module)> {
        self.mods.iter().enumerate()
    }

    pub fn def(&self, id: DefId) -> &Def {
        &self.defs[id]
    }

    /// Every item, by id.
    pub fn all_defs(&self) -> impl Iterator<Item = (DefId, &Def)> {
        self.defs.iter().enumerate()
    }

    /// What the walk learned about a type of the repository: its fields, methods and derives.
    pub fn type_info(&self, id: DefId) -> Option<&TypeInfo> {
        self.types.get(&id)
    }

    fn load(&mut self, rel: &str) -> Option<FileId> {
        if let Some(id) = self.file_ids.get(rel) {
            return Some(*id);
        }
        let text = std::fs::read_to_string(self.root.join(rel)).ok()?;
        let file: &'static SourceFile = Box::leak(Box::new(SourceFile::parse(rel.to_string(), text)));
        if let Some(error) = &file.error {
            self.diagnostics.push(format!("{rel}:{error}; the file is left out"));
        }
        if file.generated {
            self.stats.generated_files.push(rel.to_string());
        }
        let id = self.files.len();
        self.files.push(file);
        self.file_owner.push(None);
        self.file_ids.insert(rel.to_string(), id);
        Some(id)
    }

    fn package_of(&self, file: &str) -> Option<usize> {
        self.packages
            .iter()
            .enumerate()
            .filter(|(_, p)| p.dir.is_empty() || file.starts_with(&format!("{}/", p.dir)))
            .max_by_key(|(_, p)| p.dir.len())
            .map(|(i, _)| i)
    }

    fn load_crates(&mut self, listed: &[String]) {
        let mut targets = vec![];
        for (index, package) in self.packages.iter().enumerate() {
            let lib_name = package.lib.as_ref().map(|l| l.name.clone());
            if let Some(lib) = &package.lib {
                targets.push((index, lib.name.clone(), lib.root.clone(), None, false));
            }
            for bin in &package.bins {
                targets.push((index, bin.name.clone(), bin.root.clone(), lib_name.clone(), false));
            }
            for test in &package.tests {
                targets.push((index, test.name.clone(), test.root.clone(), lib_name.clone(), true));
            }
        }
        let mut lib_crates: HashMap<String, CrateId> = HashMap::new();
        let mut pending_externs = vec![];
        for (package, name, root, own_lib, dev) in targets {
            let Some(krate) = self.add_crate(package, &name, &root) else { continue };
            if own_lib.is_none() {
                lib_crates.insert(self.packages[package].dir.clone(), krate);
                lib_crates.insert(format!("@name:{}", self.packages[package].name), krate);
            }
            pending_externs.push((krate, package, own_lib, dev));
        }
        // Files no crate root reaches: read each as a crate of its own, so its code still counts.
        let mut orphans: Vec<String> = listed
            .iter()
            .filter(|f| !self.file_ids.contains_key(*f) && !self.test_files.contains(*f))
            // Files below a test-only module (`#[cfg(test)] mod tests;` and its `tests/` folder).
            .filter(|f| !self.test_files.iter().any(|t| f.starts_with(&format!("{}/", child_dir(t)))))
            .cloned()
            .collect();
        orphans.sort();
        for file in orphans {
            if self.file_ids.contains_key(&file) {
                continue;
            }
            let Some(package) = self.package_of(&file) else { continue };
            if let Some(krate) = self.add_crate(package, "", &file) {
                let lib = self.packages[package].lib.as_ref().map(|l| l.name.clone());
                let dev = crate::cargo::is_excluded(&self.packages[package].dir, &file);
                pending_externs.push((krate, package, lib, dev));
                eprintln!("shallowlint-rust: {file} is not reached from a crate root; read on its own");
            }
        }
        for (krate, package, own_lib, dev) in pending_externs {
            let mut externs = HashMap::new();
            let dev_deps: &[crate::cargo::Dep] = if dev { &self.packages[package].dev_deps } else { &[] };
            for dep in self.packages[package].deps.iter().chain(dev_deps) {
                let local = dep
                    .path
                    .as_ref()
                    .and_then(|p| lib_crates.get(p))
                    .or_else(|| lib_crates.get(&format!("@name:{}", dep.package)));
                externs.insert(
                    dep.name.clone(),
                    match local {
                        Some(c) => Extern::Local(*c),
                        None => Extern::External(dep.package.clone()),
                    },
                );
            }
            if let Some(lib) = own_lib {
                if let Some(c) = lib_crates.get(&self.packages[package].dir) {
                    if *c != krate {
                        externs.insert(lib, Extern::Local(*c));
                    }
                }
            }
            self.crates[krate].externs = externs;
        }
    }

    fn add_crate(&mut self, package: usize, name: &str, root: &str) -> Option<CrateId> {
        let file = self.load(root)?;
        let krate = self.crates.len();
        let test = crate::cargo::is_excluded(&self.packages[package].dir, root);
        self.crates.push(Crate { name: name.to_string(), package, root: 0, externs: HashMap::new(), test });
        let module = self.load_module(krate, None, file, child_dir(root), None, false);
        self.crates[krate].root = module;
        Some(krate)
    }

    /// Adds a module and, below it, the modules it declares. `inline` holds the items of an inline `mod {}`.
    fn load_module(
        &mut self,
        krate: CrateId,
        parent: Option<ModId>,
        file: FileId,
        dir: String,
        inline: Option<&'static [Item]>,
        test: bool,
    ) -> ModId {
        if self.file_owner[file].is_none() {
            self.file_owner[file] = Some(krate);
            if let Some(p) = self.package_of(&self.files[file].rel) {
                self.file_package.insert(file, p);
            }
        }
        let id = self.mods.len();
        self.mods.push(Module {
            krate,
            parent,
            file,
            dir: dir.clone(),
            items: vec![],
            types: HashMap::new(),
            values: HashMap::new(),
            globs: vec![],
            test,
        });
        let source = self.files[file];
        let items: &'static [Item] = match inline {
            Some(items) => items,
            None => match &source.ast {
                Some(ast) => &ast.items,
                None => &[],
            },
        };
        self.add_items(id, file, items, &dir, inline.is_some());
        id
    }

    fn add_items(&mut self, id: ModId, file: FileId, items: &'static [Item], dir: &str, inline: bool) {
        let krate = self.mods[id].krate;
        let source = self.files[file];
        for item in items {
            match item {
                Item::Mod(m) => {
                    let name = m.ident.to_string();
                    let attr_path = path_attr(&m.attrs);
                    if let Some((_, content)) = &m.content {
                        let test = self.mods[id].test || self.cfg_test(file, &m.attrs);
                        let child_dir = match &attr_path {
                            Some(p) => cargo::join(dir, p),
                            None => cargo::join(dir, &name),
                        };
                        let child = self.load_module(krate, Some(id), file, child_dir, Some(content), test);
                        if !test {
                            self.add_mod_def(id, file, &m.ident, &m.vis, child);
                        }
                        continue;
                    }
                    let base = if inline { dir.to_string() } else { dir_of(&source.rel) };
                    let candidates = match &attr_path {
                        Some(p) => vec![cargo::join(&base, p)],
                        None => {
                            vec![cargo::join(dir, &format!("{name}.rs")), cargo::join(dir, &format!("{name}/mod.rs"))]
                        }
                    };
                    if self.mods[id].test || self.cfg_test(file, &m.attrs) {
                        self.test_files.extend(candidates);
                        continue;
                    }
                    let Some(path) = candidates.iter().find(|c| self.listed.contains(*c)).cloned() else { continue };
                    let Some(child_file) = self.load(&path) else { continue };
                    let child = self.load_module(krate, Some(id), child_file, child_dir(&path), None, false);
                    self.add_mod_def(id, file, &m.ident, &m.vis, child);
                }
                Item::Macro(mac) if mac.mac.path.is_ident("include") => {
                    match syn::parse2::<syn::LitStr>(mac.mac.tokens.clone()) {
                        Ok(lit) => {
                            let path = cargo::join(&dir_of(&source.rel), &lit.value());
                            if let Some(included) = self.load(&path) {
                                if self.file_owner[included].is_none() {
                                    self.file_owner[included] = Some(krate);
                                }
                                let inner: &'static [Item] = match &self.files[included].ast {
                                    Some(ast) => &ast.items,
                                    None => &[],
                                };
                                self.add_items(id, included, inner, dir, true);
                            }
                        }
                        Err(_) => {
                            self.stats.out_dir_includes += 1;
                            let at = source.line(source.byte(mac.mac.path.span()));
                            self.diagnostics.push(format!(
                                "{}:{at}: include! of a computed path (build script output) is not read; the names it declares are unknown",
                                source.rel
                            ));
                        }
                    }
                }
                Item::Macro(mac) => {
                    if let Some(name) = mac.ident.as_ref().filter(|_| mac.mac.path.is_ident("macro_rules")) {
                        let calls = self.macros.entry(name.to_string()).or_default();
                        called_macros(mac.mac.tokens.clone(), calls);
                        continue;
                    }
                    // `define_class!( struct X; impl X { … } )`, `thread_local! { static … }`: a body that reads as
                    // items is taken as written. Of one that does not only the names it uses are read.
                    match macro_items(&mac.mac) {
                        Some(inner) => self.add_items(id, file, inner, dir, inline),
                        None => {
                            self.stats.item_macros += 1;
                            self.mods[id].items.push((file, item));
                        }
                    }
                }
                _ => self.mods[id].items.push((file, item)),
            }
        }
    }

    fn add_mod_def(&mut self, parent: ModId, file: FileId, ident: &syn::Ident, vis: &Visibility, child: ModId) {
        let at = self.files[file].byte(ident.span());
        let def = self.push_def(Def {
            kind: Kind::Mod,
            name: ident.to_string(),
            module: parent,
            file,
            at,
            vis: vis_of(vis),
            parent: None,
            src: Src::None,
            key: None,
            target: Some(child),
        });
        self.mods[parent].types.entry(ident.to_string()).or_default().push(def);
    }

    fn push_def(&mut self, def: Def) -> DefId {
        self.defs.push(def);
        self.defs.len() - 1
    }

    /// Whether a macro takes a format string: a known one, or one of the repository that calls such a macro.
    pub fn formats(&self, name: &str) -> bool {
        let mut seen: Vec<&str> = vec![name];
        let mut next = 0;
        while let Some(&name) = seen.get(next) {
            if FORMAT_MACROS.contains(&name) {
                return true;
            }
            for called in self.macros.get(name).into_iter().flatten() {
                if !seen.contains(&called.as_str()) {
                    seen.push(called);
                }
            }
            next += 1;
        }
        false
    }

    /// Whether a module's items from a file are the owning crate's walk of it.
    pub fn owns(&self, module: ModId, file: FileId) -> bool {
        self.file_owner[file] == Some(self.mods[module].krate)
    }

    /// Whether a module's items from a file are the model's: the owning crate's walk, not generated code.
    pub fn emits(&self, module: ModId, file: FileId) -> bool {
        self.owns(module, file) && !self.files[file].generated
    }

    /// Test-only code left out of a crate's own code: `#[cfg(test)]` items, outside a test crate.
    pub fn cfg_test(&self, file: FileId, attrs: &[Attribute]) -> bool {
        !self.in_test_crate(file) && is_cfg_test(attrs)
    }

    /// A `#[test]` or `#[bench]` function outside a test crate.
    pub fn test_fn(&self, file: FileId, attrs: &[Attribute]) -> bool {
        !self.in_test_crate(file) && is_test_fn(attrs)
    }

    fn in_test_crate(&self, file: FileId) -> bool {
        self.file_owner.get(file).copied().flatten().is_some_and(|k| self.crates[k].test)
    }

    fn key_of(&self, file: FileId, at: usize, emit: bool) -> Option<String> {
        emit.then(|| format!("{}:{}", self.files[file].rel, self.files[file].pos(at).2))
    }

    // Every argument is a field of the definition; a struct for them would only be built here.
    #[allow(clippy::too_many_arguments)]
    fn add_def(
        &mut self,
        module: ModId,
        file: FileId,
        ident: &syn::Ident,
        kind: Kind,
        vis: Vis,
        parent: Option<DefId>,
        src: Src,
        emit: bool,
    ) -> DefId {
        let at = self.files[file].byte(ident.span());
        let key = self.key_of(file, at, emit);
        self.push_def(Def { kind, name: ident.to_string(), module, file, at, vis, parent, src, key, target: None })
    }

    fn bind(&mut self, module: ModId, ns: Ns, name: &str, def: DefId) {
        let map = match ns {
            Ns::Type => &mut self.mods[module].types,
            Ns::Value => &mut self.mods[module].values,
        };
        let list = map.entry(name.to_string()).or_default();
        if !list.contains(&def) {
            list.push(def);
        }
    }

    fn collect(&mut self) {
        for module in 0..self.mods.len() {
            let items = self.mods[module].items.clone();
            for (file, item) in items {
                let emit = self.emits(module, file) && !self.mods[module].test;
                self.collect_item(module, file, item, emit);
            }
        }
    }

    fn collect_item(&mut self, module: ModId, file: FileId, item: &'static Item, emit: bool) {
        let attrs: &[Attribute] = match item {
            Item::Struct(i) => &i.attrs,
            Item::Enum(i) => &i.attrs,
            Item::Union(i) => &i.attrs,
            Item::Trait(i) => &i.attrs,
            Item::Type(i) => &i.attrs,
            Item::Fn(i) => &i.attrs,
            Item::Const(i) => &i.attrs,
            Item::Static(i) => &i.attrs,
            Item::Use(i) => &i.attrs,
            Item::Impl(i) => &i.attrs,
            _ => &[],
        };
        if self.cfg_test(file, attrs) {
            return;
        }
        match item {
            Item::Struct(s) => {
                let vis = vis_of(&s.vis);
                let def = self.add_def(module, file, &s.ident, Kind::Struct, vis, None, Src::Item(item), emit);
                self.bind(module, Ns::Type, &s.ident.to_string(), def);
                if !matches!(s.fields, Fields::Named(_)) {
                    self.bind(module, Ns::Value, &s.ident.to_string(), def);
                }
                let fields = self.fields(module, file, &s.fields, def, emit);
                let error = derives(&s.attrs).iter().any(|d| d == "Error");
                self.types.insert(def, TypeInfo { fields, error, ..Default::default() });
            }
            Item::Union(u) => {
                let def =
                    self.add_def(module, file, &u.ident, Kind::Union, vis_of(&u.vis), None, Src::Item(item), emit);
                self.bind(module, Ns::Type, &u.ident.to_string(), def);
                let fields = self.named_fields(module, file, u.fields.named.iter(), def, emit);
                self.types.insert(def, TypeInfo { fields, ..Default::default() });
            }
            Item::Enum(e) => {
                let vis = vis_of(&e.vis);
                let def = self.add_def(module, file, &e.ident, Kind::Enum, vis, None, Src::Item(item), emit);
                self.bind(module, Ns::Type, &e.ident.to_string(), def);
                let mut variants = vec![];
                for v in &e.variants {
                    if self.cfg_test(file, &v.attrs) {
                        continue;
                    }
                    variants.push(self.add_def(
                        module,
                        file,
                        &v.ident,
                        Kind::Variant,
                        vis,
                        Some(def),
                        Src::Variant(v),
                        emit,
                    ));
                }
                let error = derives(&e.attrs).iter().any(|d| d == "Error");
                self.types.insert(def, TypeInfo { variants, error, ..Default::default() });
            }
            Item::Trait(t) => {
                let vis = vis_of(&t.vis);
                let def = self.add_def(module, file, &t.ident, Kind::Trait, vis, None, Src::Item(item), emit);
                self.bind(module, Ns::Type, &t.ident.to_string(), def);
                let mut info = TypeInfo::default();
                for ti in &t.items {
                    match ti {
                        TraitItem::Fn(f) if !self.cfg_test(file, &f.attrs) => {
                            let m = self.add_def(
                                module,
                                file,
                                &f.sig.ident,
                                Kind::Method,
                                vis,
                                Some(def),
                                Src::TraitFn(f, t),
                                emit,
                            );
                            info.assoc.entry(f.sig.ident.to_string()).or_default().push(m);
                        }
                        TraitItem::Const(c) if !self.cfg_test(file, &c.attrs) => {
                            let m = self.add_def(
                                module,
                                file,
                                &c.ident,
                                Kind::AssocConst,
                                vis,
                                Some(def),
                                Src::TraitConst(c, t),
                                emit,
                            );
                            info.assoc.entry(c.ident.to_string()).or_default().push(m);
                        }
                        _ => {}
                    }
                }
                self.types.insert(def, info);
            }
            Item::Type(t) => {
                let def =
                    self.add_def(module, file, &t.ident, Kind::Alias, vis_of(&t.vis), None, Src::Item(item), emit);
                self.bind(module, Ns::Type, &t.ident.to_string(), def);
            }
            Item::Fn(f) => {
                if self.test_fn(file, &f.attrs) {
                    return;
                }
                let def =
                    self.add_def(module, file, &f.sig.ident, Kind::Fn, vis_of(&f.vis), None, Src::Item(item), emit);
                self.bind(module, Ns::Value, &f.sig.ident.to_string(), def);
            }
            Item::Const(c) => {
                if c.ident == "_" {
                    return;
                }
                let def =
                    self.add_def(module, file, &c.ident, Kind::Const, vis_of(&c.vis), None, Src::Item(item), emit);
                self.bind(module, Ns::Value, &c.ident.to_string(), def);
            }
            Item::Static(s) => {
                let def =
                    self.add_def(module, file, &s.ident, Kind::Static, vis_of(&s.vis), None, Src::Item(item), emit);
                self.bind(module, Ns::Value, &s.ident.to_string(), def);
            }
            Item::Use(u) => {
                let line = self.files[file].line(self.files[file].byte(u.use_token.span));
                let public = !matches!(u.vis, Visibility::Inherited);
                let mut out = vec![];
                flatten_use(&u.tree, &mut vec![], &mut out, self.files[file]);
                for (path, alias) in out {
                    self.uses.push(UseEntry {
                        module,
                        file,
                        path,
                        leading: u.leading_colon.is_some(),
                        alias,
                        public,
                        line,
                        done: false,
                    });
                }
            }
            Item::ExternCrate(e) => {
                let name = e.rename.as_ref().map(|(_, i)| i.to_string()).unwrap_or_else(|| e.ident.to_string());
                let krate = self.mods[module].krate;
                if let Some(Extern::Local(c)) = self.crates[krate].externs.get(&e.ident.to_string()) {
                    let root = self.crates[*c].root;
                    let at = self.files[file].byte(e.ident.span());
                    let def = self.push_def(Def {
                        kind: Kind::Mod,
                        name: name.clone(),
                        module,
                        file,
                        at,
                        vis: vis_of(&e.vis),
                        parent: None,
                        src: Src::None,
                        key: None,
                        target: Some(root),
                    });
                    self.bind(module, Ns::Type, &name, def);
                }
            }
            Item::Impl(i) => {
                self.impls.push(ImplInfo {
                    module,
                    file,
                    item: i,
                    target: None,
                    trait_def: None,
                    trait_name: None,
                    emit,
                });
            }
            _ => {}
        }
    }

    fn fields(&mut self, module: ModId, file: FileId, fields: &'static Fields, owner: DefId, emit: bool) -> Vec<DefId> {
        match fields {
            Fields::Named(n) => self.named_fields(module, file, n.named.iter(), owner, emit),
            Fields::Unnamed(u) => {
                let mut out = vec![];
                for (i, f) in u.unnamed.iter().enumerate() {
                    if self.cfg_test(file, &f.attrs) {
                        continue;
                    }
                    let at = self.files[file].byte(f.span());
                    let key = self.key_of(file, at, emit);
                    out.push(self.push_def(Def {
                        kind: Kind::Field,
                        name: i.to_string(),
                        module,
                        file,
                        at,
                        vis: vis_of(&f.vis),
                        parent: Some(owner),
                        src: Src::Field(f),
                        key,
                        target: None,
                    }));
                }
                out
            }
            Fields::Unit => vec![],
        }
    }

    fn named_fields(
        &mut self,
        module: ModId,
        file: FileId,
        fields: impl Iterator<Item = &'static syn::Field>,
        owner: DefId,
        emit: bool,
    ) -> Vec<DefId> {
        let mut out = vec![];
        for f in fields {
            if self.cfg_test(file, &f.attrs) {
                continue;
            }
            let Some(ident) = &f.ident else { continue };
            out.push(self.add_def(module, file, ident, Kind::Field, vis_of(&f.vis), Some(owner), Src::Field(f), emit));
        }
        out
    }

    // ---- name resolution ----

    /// Names a module binds, its globs included.
    pub fn lookup(&self, module: ModId, name: &str, ns: Ns) -> Vec<DefId> {
        let mut seen = HashSet::new();
        self.lookup_in(module, name, ns, &mut seen)
    }

    fn lookup_in(&self, module: ModId, name: &str, ns: Ns, seen: &mut HashSet<ModId>) -> Vec<DefId> {
        if !seen.insert(module) {
            return vec![];
        }
        let m = &self.mods[module];
        let direct = match ns {
            Ns::Type => m.types.get(name),
            Ns::Value => m.values.get(name),
        };
        if let Some(list) = direct {
            if !list.is_empty() {
                return list.clone();
            }
        }
        let mut out = vec![];
        for glob in &m.globs {
            let def = &self.defs[*glob];
            match def.kind {
                Kind::Mod => {
                    for d in self.lookup_in(def.target.unwrap(), name, ns, seen) {
                        if !out.contains(&d) {
                            out.push(d);
                        }
                    }
                }
                Kind::Enum => {
                    if let Some(info) = self.types.get(glob) {
                        out.extend(info.variants.iter().copied().filter(|v| self.defs[*v].name == name));
                    }
                }
                _ => {}
            }
        }
        out
    }

    pub fn crate_root(&self, module: ModId) -> ModId {
        self.crates[self.mods[module].krate].root
    }

    /// The first segment of a path: `crate`, `self`, `super`, a name in scope, or a dependency.
    pub fn resolve_first(&self, module: ModId, name: &str, ns: Ns, leading: bool) -> First {
        if !leading {
            match name {
                "crate" => return First::Module(self.crate_root(module)),
                "self" => return First::Module(module),
                "super" => return self.mods[module].parent.map(First::Module).unwrap_or(First::None),
                _ => {}
            }
            let local = self.lookup(module, name, ns);
            if !local.is_empty() {
                return First::Defs(local);
            }
        }
        match self.crates[self.mods[module].krate].externs.get(name) {
            Some(Extern::Local(c)) => First::Module(self.crates[*c].root),
            Some(Extern::External(package)) => First::External(package.clone()),
            None if STD_CRATES.contains(&name) => First::Std,
            None => First::None,
        }
    }

    /// The items a path names, following modules and enums; None past an item of another crate or std.
    pub fn resolve_path(&self, module: ModId, leading: bool, segments: &[String], ns: Ns) -> Vec<DefId> {
        let Some((first, rest)) = segments.split_first() else { return vec![] };
        let first_ns = if rest.is_empty() { ns } else { Ns::Type };
        let mut current: Vec<Scope> = match self.resolve_first(module, first, first_ns, leading) {
            First::Module(m) => vec![Scope::Module(m)],
            First::Defs(defs) => defs.into_iter().map(|d| self.scope_of(d)).collect(),
            _ => return vec![],
        };
        for (i, segment) in rest.iter().enumerate() {
            let last = i + 1 == rest.len();
            let seg_ns = if last { ns } else { Ns::Type };
            let mut next = vec![];
            for scope in &current {
                match scope {
                    Scope::Module(m) => {
                        if segment == "super" {
                            if let Some(p) = self.mods[*m].parent {
                                next.push(Scope::Module(p));
                            }
                            continue;
                        }
                        if segment == "self" {
                            next.push(Scope::Module(*m));
                            continue;
                        }
                        for d in self.lookup(*m, segment, seg_ns) {
                            next.push(self.scope_of(d));
                        }
                    }
                    Scope::Def(d) => {
                        if let Some(info) = self.types.get(d) {
                            for v in &info.variants {
                                if self.defs[*v].name == *segment {
                                    next.push(Scope::Def(*v));
                                }
                            }
                        }
                    }
                }
            }
            if next.is_empty() {
                return vec![];
            }
            current = next;
        }
        let mut out = vec![];
        for scope in current {
            let def = match scope {
                Scope::Def(d) => d,
                Scope::Module(m) => match self.module_def(m) {
                    Some(d) => d,
                    None => continue,
                },
            };
            if !out.contains(&def) {
                out.push(def);
            }
        }
        out
    }

    fn scope_of(&self, def: DefId) -> Scope {
        match self.defs[def].target {
            Some(m) if self.defs[def].kind == Kind::Mod => Scope::Module(m),
            _ => Scope::Def(def),
        }
    }

    /// The `mod` item that declares a module.
    fn module_def(&self, module: ModId) -> Option<DefId> {
        let parent = self.mods[module].parent?;
        self.mods[parent]
            .types
            .values()
            .flatten()
            .copied()
            .find(|d| self.defs[*d].kind == Kind::Mod && self.defs[*d].target == Some(module))
    }

    fn resolve_uses(&mut self) {
        for _round in 0..16 {
            let mut progress = false;
            for index in 0..self.uses.len() {
                if self.uses[index].done {
                    continue;
                }
                let entry = &self.uses[index];
                let segments: Vec<String> = entry.path.iter().map(|(s, _)| s.clone()).collect();
                let module = entry.module;
                let leading = entry.leading;
                match entry.alias.clone() {
                    None => {
                        let targets = self.resolve_path(module, leading, &segments, Ns::Type);
                        let targets: Vec<DefId> = targets
                            .into_iter()
                            .filter(|d| matches!(self.defs[*d].kind, Kind::Mod | Kind::Enum))
                            .collect();
                        let crate_root = segments.len() == 1
                            && matches!(self.resolve_first(module, &segments[0], Ns::Type, leading), First::Module(_));
                        if targets.is_empty() && crate_root {
                            // `use crate::*` or `use dep::*`: a crate root has no `mod` item; bind its names.
                            if let First::Module(m) = self.resolve_first(module, &segments[0], Ns::Type, leading) {
                                let names: Vec<(String, Vec<DefId>, Ns)> = self.mods[m]
                                    .types
                                    .iter()
                                    .map(|(k, v)| (k.clone(), v.clone(), Ns::Type))
                                    .chain(self.mods[m].values.iter().map(|(k, v)| (k.clone(), v.clone(), Ns::Value)))
                                    .collect();
                                for (name, defs, ns) in names {
                                    for d in defs {
                                        self.bind(module, ns, &name, d);
                                    }
                                }
                                self.uses[index].done = true;
                                progress = true;
                            }
                            continue;
                        }
                        if !targets.is_empty() {
                            for t in targets {
                                if !self.mods[module].globs.contains(&t) {
                                    self.mods[module].globs.push(t);
                                }
                            }
                            self.uses[index].done = true;
                            progress = true;
                        }
                    }
                    Some((alias, _)) => {
                        let mut found = false;
                        // `use foo::{self}` is the path itself.
                        let (segments, alias) = if segments.last().map(|s| s == "self").unwrap_or(false) {
                            let trimmed = segments[..segments.len() - 1].to_vec();
                            let name =
                                if alias == "self" { trimmed.last().cloned().unwrap_or_default() } else { alias };
                            (trimmed, name)
                        } else {
                            (segments, alias)
                        };
                        if segments.len() == 1 {
                            if let First::Module(m) = self.resolve_first(module, &segments[0], Ns::Type, leading) {
                                if self.mods[m].parent.is_none() && segments[0] != "self" {
                                    // A dependency's crate root, bound under a name.
                                    let at = self.uses[index].path[0].1;
                                    let file = self.uses[index].file;
                                    let def = self.push_def(Def {
                                        kind: Kind::Mod,
                                        name: alias.clone(),
                                        module,
                                        file,
                                        at,
                                        vis: Vis::Private,
                                        parent: None,
                                        src: Src::None,
                                        key: None,
                                        target: Some(m),
                                    });
                                    self.bind(module, Ns::Type, &alias, def);
                                    self.uses[index].done = true;
                                    progress = true;
                                    continue;
                                }
                            }
                        }
                        for ns in [Ns::Type, Ns::Value] {
                            for d in self.resolve_path(module, leading, &segments, ns) {
                                found = true;
                                self.bind(module, ns, &alias, d);
                            }
                        }
                        if found {
                            self.uses[index].done = true;
                            progress = true;
                        }
                    }
                }
            }
            if !progress {
                break;
            }
        }
    }

    // ---- impls ----

    /// The type or trait of the repository a type names, through aliases.
    pub fn type_def(&self, module: ModId, ty: &syn::Type) -> Option<DefId> {
        let mut depth = 0;
        let mut module = module;
        let mut ty = ty;
        loop {
            depth += 1;
            if depth > 8 {
                return None;
            }
            match ty {
                syn::Type::Path(p) if p.qself.is_none() => {
                    let segments: Vec<String> = p.path.segments.iter().map(|s| s.ident.to_string()).collect();
                    let defs = self.resolve_path(module, p.path.leading_colon.is_some(), &segments, Ns::Type);
                    let def = *defs.first()?;
                    match self.defs[def].kind {
                        Kind::Struct | Kind::Enum | Kind::Union | Kind::Trait => return Some(def),
                        Kind::Alias => {
                            let Src::Item(Item::Type(alias)) = self.defs[def].src else { return None };
                            module = self.defs[def].module;
                            ty = &alias.ty;
                        }
                        _ => return None,
                    }
                }
                syn::Type::TraitObject(t) => {
                    for bound in &t.bounds {
                        if let syn::TypeParamBound::Trait(tb) = bound {
                            let segments: Vec<String> = tb.path.segments.iter().map(|s| s.ident.to_string()).collect();
                            let defs = self.resolve_path(module, tb.path.leading_colon.is_some(), &segments, Ns::Type);
                            if let Some(d) = defs.first() {
                                return Some(*d);
                            }
                        }
                    }
                    return None;
                }
                syn::Type::Paren(p) => ty = &p.elem,
                syn::Type::Group(g) => ty = &g.elem,
                syn::Type::Reference(r) => ty = &r.elem,
                _ => return None,
            }
        }
    }

    fn attach_impls(&mut self) {
        for index in 0..self.impls.len() {
            let (module, file, item, emit) = {
                let i = &self.impls[index];
                (i.module, i.file, i.item, i.emit)
            };
            let target = self
                .type_def(module, &item.self_ty)
                .filter(|d| matches!(self.defs[*d].kind, Kind::Struct | Kind::Enum | Kind::Union | Kind::Trait));
            let (trait_def, trait_name) = match &item.trait_ {
                Some((_, path, _)) => {
                    let segments: Vec<String> = path.segments.iter().map(|s| s.ident.to_string()).collect();
                    let defs = self.resolve_path(module, path.leading_colon.is_some(), &segments, Ns::Type);
                    (defs.into_iter().find(|d| self.defs[*d].kind == Kind::Trait), Some(last_ident(path)))
                }
                None => (None, None),
            };
            self.impls[index].target = target;
            self.impls[index].trait_def = trait_def;
            self.impls[index].trait_name = trait_name.clone();
            let Some(target) = target else { continue };
            let inherent = item.trait_.is_none();
            let mut added: Vec<(String, DefId, bool)> = vec![];
            for ii in &item.items {
                match ii {
                    ImplItem::Fn(f) if !self.cfg_test(file, &f.attrs) && !self.test_fn(file, &f.attrs) => {
                        let vis = if inherent { vis_of(&f.vis) } else { Vis::Public };
                        let def = self.add_def(
                            module,
                            file,
                            &f.sig.ident,
                            Kind::Method,
                            vis,
                            Some(target),
                            Src::ImplFn(f, item),
                            emit,
                        );
                        added.push((f.sig.ident.to_string(), def, f.sig.receiver().is_some()));
                    }
                    ImplItem::Const(c) if !self.cfg_test(file, &c.attrs) => {
                        let vis = if inherent { vis_of(&c.vis) } else { Vis::Public };
                        let def = self.add_def(
                            module,
                            file,
                            &c.ident,
                            Kind::AssocConst,
                            vis,
                            Some(target),
                            Src::ImplConst(c, item),
                            emit,
                        );
                        added.push((c.ident.to_string(), def, false));
                    }
                    _ => {}
                }
            }
            let info = self.types.entry(target).or_default();
            for (name, def, receiver) in added {
                if inherent {
                    info.assoc.entry(name).or_default().push(def);
                    if receiver {
                        info.self_methods += 1;
                    }
                } else {
                    info.trait_assoc.entry(name).or_default().push(def);
                }
            }
            if let Some((_, path, _)) = &item.trait_ {
                let written = written_path(path);
                if !info.supertypes.contains(&written) {
                    info.supertypes.push(written);
                }
            }
            if let Some(name) = &trait_name {
                if name == "Error" {
                    info.error = true;
                }
                if !VALUE_TRAITS.contains(&name.as_str()) {
                    info.behaviour_trait = true;
                }
            }
            if let Some(t) = trait_def {
                if !info.traits.contains(&t) {
                    info.traits.push(t);
                }
            }
        }
        // Supertraits, for methods called on `dyn Trait` and bounded generics.
        for def in 0..self.defs.len() {
            if self.defs[def].kind != Kind::Trait {
                continue;
            }
            let Src::Item(Item::Trait(t)) = self.defs[def].src else { continue };
            let module = self.defs[def].module;
            let mut supers = vec![];
            let mut written = vec![];
            for bound in &t.supertraits {
                if let syn::TypeParamBound::Trait(tb) = bound {
                    written.push(written_path(&tb.path));
                    let segments: Vec<String> = tb.path.segments.iter().map(|s| s.ident.to_string()).collect();
                    for d in self.resolve_path(module, tb.path.leading_colon.is_some(), &segments, Ns::Type) {
                        if self.defs[d].kind == Kind::Trait && d != def {
                            supers.push(d);
                        }
                    }
                }
            }
            let info = self.types.entry(def).or_default();
            info.traits = supers;
            info.supertypes = written;
        }
    }

    /// Associated items of a type by name: inherent first, then trait impls, then the traits' defaults; for a trait,
    /// its own and its supertraits'.
    pub fn assoc(&self, def: DefId, name: &str) -> Vec<DefId> {
        let mut seen = HashSet::new();
        self.assoc_in(def, name, &mut seen)
    }

    fn assoc_in(&self, def: DefId, name: &str, seen: &mut HashSet<DefId>) -> Vec<DefId> {
        if !seen.insert(def) {
            return vec![];
        }
        let Some(info) = self.types.get(&def) else { return vec![] };
        if let Some(list) = info.assoc.get(name) {
            return list.clone();
        }
        if let Some(list) = info.trait_assoc.get(name) {
            return list.clone();
        }
        let mut out = vec![];
        for t in &info.traits {
            for d in self.assoc_in(*t, name, seen) {
                if !out.contains(&d) {
                    out.push(d);
                }
            }
        }
        out
    }

    pub fn std_crate(name: &str) -> bool {
        STD_CRATES.contains(&name)
    }
}

pub enum First {
    Module(ModId),
    Defs(Vec<DefId>),
    External(String),
    Std,
    None,
}

#[derive(Clone, Copy)]
enum Scope {
    Module(ModId),
    Def(DefId),
}

/// A path of a `use`, each segment with its offset.
type UsePath = Vec<(String, usize)>;

fn flatten_use(
    tree: &UseTree,
    prefix: &mut UsePath,
    out: &mut Vec<(UsePath, Option<(String, usize)>)>,
    file: &SourceFile,
) {
    match tree {
        UseTree::Path(p) => {
            prefix.push((p.ident.to_string(), file.byte(p.ident.span())));
            flatten_use(&p.tree, prefix, out, file);
            prefix.pop();
        }
        UseTree::Name(n) => {
            let mut path = prefix.clone();
            let at = file.byte(n.ident.span());
            path.push((n.ident.to_string(), at));
            out.push((path, Some((n.ident.to_string(), at))));
        }
        UseTree::Rename(r) => {
            let mut path = prefix.clone();
            path.push((r.ident.to_string(), file.byte(r.ident.span())));
            out.push((path, Some((r.rename.to_string(), file.byte(r.rename.span())))));
        }
        UseTree::Glob(_) => out.push((prefix.clone(), None)),
        UseTree::Group(g) => {
            for t in &g.items {
                flatten_use(t, prefix, out, file);
            }
        }
    }
}

/// A path as the source writes it, without generic arguments: `fmt::Display`, `Iterator`.
fn written_path(path: &syn::Path) -> String {
    let segments: Vec<String> = path.segments.iter().map(|s| s.ident.to_string()).collect();
    let joined = segments.join("::");
    if path.leading_colon.is_some() {
        format!("::{joined}")
    } else {
        joined
    }
}

/// The names of the macros called in tokens: `eprintln` of `eprintln!(…)`.
fn called_macros(tokens: TokenStream, names: &mut HashSet<String>) {
    let trees: Vec<TokenTree> = tokens.into_iter().collect();
    for (i, tree) in trees.iter().enumerate() {
        match (tree, trees.get(i + 1), trees.get(i + 2)) {
            (TokenTree::Ident(name), Some(TokenTree::Punct(p)), Some(TokenTree::Group(_))) if p.as_char() == '!' => {
                names.insert(name.to_string());
            }
            (TokenTree::Group(group), ..) => called_macros(group.stream(), names),
            _ => {}
        }
    }
}

/// The body of an item-level macro call read as items, when it parses as such; None for a body of its own grammar.
fn macro_items(mac: &syn::Macro) -> Option<&'static [Item]> {
    if mac.tokens.is_empty() {
        return None;
    }
    let file: syn::File = syn::parse2(mac.tokens.clone()).ok()?;
    if file.items.is_empty() {
        return None;
    }
    let file: &'static syn::File = Box::leak(Box::new(file));
    Some(&file.items)
}
