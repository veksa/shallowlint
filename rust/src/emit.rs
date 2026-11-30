//! The model's records from the crates and their references, printed in protocol v1's JSON: one record per line,
//! keys in a fixed order, records sorted so the same code always prints the same model.

use std::collections::{BTreeMap, BTreeSet, HashMap};

use syn::spanned::Spanned;
use syn::{Attribute, Item};

use crate::body::{Access, Out};
use crate::json::{self, Record};
use crate::tree::{self, decorators, First, Kind, ModId, Ns, Src, Vis, World};

pub const FRONTEND: &str = concat!("shallowlint-rust ", env!("CARGO_PKG_VERSION"));
pub const BACKEND: &str = "syn 2.0.117";

/// A file's model module: its path without `.rs`, `lib.rs`/`main.rs`/`mod.rs` standing for their folder.
pub fn model_id(rel: &str) -> String {
    let id = tree::module_of(rel);
    if id.is_empty() {
        rel.strip_suffix(".rs").unwrap_or(rel).to_string()
    } else {
        id
    }
}

fn module_id(w: &World, module: ModId) -> String {
    model_id(&w.file(w.module(module).file).rel)
}

/// Derives that make a struct a value even with methods: a `Copy` type is copied by its fields, which are what it
/// is. Comparing, hashing or serializing says nothing of the kind: an object with state derives them too.
const VALUE_DERIVES: &[&str] = &["Copy"];

/// A struct or union whose fields are all `pub`: fields are private by default, so making every one public exposes
/// the type as a record of its fields, whatever methods it also has.
fn all_fields_pub(src: Src) -> bool {
    let fields = match src {
        Src::Item(Item::Struct(s)) => &s.fields,
        Src::Item(Item::Union(u)) => return u.fields.named.iter().all(|f| matches!(f.vis, syn::Visibility::Public(_))),
        _ => return false,
    };
    !fields.is_empty() && fields.iter().all(|f| matches!(f.vis, syn::Visibility::Public(_)))
}

fn kind_name(kind: Kind) -> &'static str {
    match kind {
        Kind::Struct | Kind::Union => "class",
        Kind::Enum => "enum",
        Kind::Trait => "interface",
        Kind::Alias => "type",
        Kind::Fn => "function",
        Kind::Method => "method",
        Kind::Field => "field",
        Kind::Const | Kind::Static => "variable",
        Kind::Variant | Kind::AssocConst => "property",
        Kind::Mod => "module",
    }
}

fn vis_name(vis: Vis) -> &'static str {
    match vis {
        Vis::Private => "private",
        Vis::Internal => "internal",
        Vis::Public => "public",
    }
}

fn attrs_of(src: Src) -> &'static [Attribute] {
    match src {
        Src::Item(item) => match item {
            Item::Struct(i) => &i.attrs,
            Item::Enum(i) => &i.attrs,
            Item::Union(i) => &i.attrs,
            Item::Trait(i) => &i.attrs,
            Item::Type(i) => &i.attrs,
            Item::Fn(i) => &i.attrs,
            Item::Const(i) => &i.attrs,
            Item::Static(i) => &i.attrs,
            Item::Impl(i) => &i.attrs,
            _ => &[],
        },
        Src::Variant(v) => &v.attrs,
        Src::Field(f) => &f.attrs,
        Src::ImplFn(f, _) => &f.attrs,
        Src::TraitFn(f, _) => &f.attrs,
        Src::ImplConst(c, _) => &c.attrs,
        Src::TraitConst(c, _) => &c.attrs,
        Src::None => &[],
    }
}

struct ItemRec {
    file: String,
    offset: usize,
    text: String,
}

/// Prints the model.
pub fn model(w: &World, out: &Out) -> String {
    let mut s = String::new();
    s.push_str("{\"protocol\":1,\"frontend\":");
    json::string(&mut s, FRONTEND);
    s.push_str(",\"backend\":");
    json::string(&mut s, BACKEND);

    // Files that are modules: a crate's walk read them as a module, not through include!.
    let mut module_files: BTreeMap<String, BTreeSet<String>> = BTreeMap::new();
    let mut package_files: BTreeMap<usize, BTreeSet<String>> = BTreeMap::new();
    let mut module_package: HashMap<String, usize> = HashMap::new();
    for (_, m) in w.modules() {
        let file = m.file;
        if w.file_owner[file] != Some(m.krate) {
            continue;
        }
        let Some(package) = w.file_package.get(&file).copied() else { continue };
        let rel = &w.file(file).rel;
        let id = model_id(rel);
        module_files.entry(id.clone()).or_default().insert(rel.clone());
        // A package counts its own code, not its tests.
        let own = package_files.entry(package).or_default();
        if !crate::cargo::is_excluded(&w.packages[package].dir, rel) {
            own.insert(rel.clone());
        }
        module_package.entry(id).or_insert(package);
    }

    // Projects.
    s.push_str(",\"projects\":[\n");
    let mut projects: Vec<(String, String)> = vec![];
    for (package, files) in &package_files {
        let p = &w.packages[*package];
        let mut r = String::new();
        Record::new(&mut r).str("config", &p.manifest).str("dir", &p.dir).num("files", files.len()).end();
        projects.push((p.manifest.clone(), r));
    }
    projects.sort();
    push_lines(&mut s, projects.into_iter().map(|(_, r)| r));

    // Modules: every file module, and the folders above it up to its package's folder.
    s.push_str("],\"modules\":[\n");
    let mut modules: BTreeMap<String, (Option<String>, Vec<String>, String)> = BTreeMap::new();
    for (id, files) in &module_files {
        let package = &w.packages[module_package[id]];
        let mut current = id.clone();
        let mut files: Vec<String> = files.iter().cloned().collect();
        loop {
            let parent = if current == package.dir || (package.dir.is_empty() && !current.contains('/')) {
                None
            } else {
                Some(crate::cargo::parent(&current).unwrap_or_default())
            };
            let entry =
                modules.entry(current.clone()).or_insert_with(|| (parent.clone(), vec![], package.manifest.clone()));
            for f in files.drain(..) {
                if !entry.1.contains(&f) {
                    entry.1.push(f);
                }
            }
            match parent {
                Some(p) if !p.is_empty() || !package.dir.is_empty() => current = p,
                _ => break,
            }
        }
    }
    let mut lines = vec![];
    for (id, (parent, mut files, project)) in modules {
        files.sort();
        let mut r = String::new();
        Record::new(&mut r)
            .str("id", &id)
            .opt("parent", parent.as_deref())
            .strs("files", &files)
            .str("project", &project)
            .end();
        lines.push(r);
    }
    push_lines(&mut s, lines.into_iter());

    // Items.
    s.push_str("],\"items\":[\n");
    let mut items: Vec<ItemRec> = vec![];
    for (id, d) in w.all_defs() {
        let Some(key) = &d.key else { continue };
        if d.kind == Kind::Mod {
            continue;
        }
        let parent_key = match d.parent {
            Some(p) => match &w.def(p).key {
                Some(k) => Some(k.clone()),
                None => continue,
            },
            None => None,
        };
        let file = w.file(d.file);
        let (line, column, offset) = file.pos(d.at);
        let attrs = attrs_of(d.src);
        let info = w.type_info(id);
        let is_static = match d.kind {
            Kind::Variant | Kind::AssocConst => true,
            Kind::Method => match d.src {
                Src::ImplFn(f, _) => f.sig.receiver().is_none(),
                Src::TraitFn(f, _) => f.sig.receiver().is_none(),
                _ => false,
            },
            _ => false,
        };
        let readonly = match d.kind {
            Kind::Const | Kind::Variant | Kind::AssocConst => true,
            Kind::Static => {
                !matches!(d.src, Src::Item(Item::Static(st)) if !matches!(st.mutability, syn::StaticMutability::None))
            }
            _ => false,
        };
        let extends =
            matches!(d.kind, Kind::Struct | Kind::Enum | Kind::Union) && info.map(|i| i.error).unwrap_or(false);
        let abstract_ = matches!(d.src, Src::TraitFn(f, _) if f.default.is_none());
        // A function of a trait impl is called through the trait.
        let implements = matches!(d.src, Src::ImplFn(_, item) | Src::ImplConst(_, item) if item.trait_.is_some());
        let data_shape = match d.kind {
            Kind::Struct | Kind::Union => {
                info.map(|i| i.self_methods == 0 && !i.behaviour_trait).unwrap_or(true)
                    || tree::derives(attrs).iter().any(|name| VALUE_DERIVES.contains(&name.as_str()))
                    || all_fields_pub(d.src)
            }
            _ => false,
        };
        let mut r = String::new();
        let mut rec = Record::new(&mut r);
        rec.str("key", key)
            .str("name", &d.name)
            .str("kind", kind_name(d.kind))
            .str("module", &module_id(w, d.module))
            .str("file", &file.rel)
            .num("line", line)
            .num("column", column)
            .opt("parent", parent_key.as_deref())
            .bool("exported", d.vis != Vis::Private)
            .str("visibility", vis_name(d.vis))
            .bool("static", is_static)
            .bool("readonly", readonly)
            .strs("decorators", &decorators(attrs))
            .raw("forwardsTo", "null")
            .bool("constructorLogic", false)
            .bool("constant", d.kind == Kind::Const)
            .opt("extends", extends.then_some("Error"));
        if abstract_ {
            rec.bool("abstract", true);
        }
        if data_shape {
            rec.bool("dataShape", true);
        }
        if implements {
            rec.bool("implements", true);
        }
        if let Some(info) = info.filter(|i| !i.supertypes.is_empty()) {
            rec.strs("supertypes", &info.supertypes);
        }
        rec.end();
        items.push(ItemRec { file: file.rel.clone(), offset, text: r });
    }
    items.sort_by(|a, b| a.file.cmp(&b.file).then(a.offset.cmp(&b.offset)));
    push_lines(&mut s, items.into_iter().map(|i| i.text));

    // References, and the import edges they make.
    s.push_str("],\"references\":[\n");
    let mut refs: Vec<(String, usize, String, String)> = vec![];
    let mut edges: BTreeMap<(String, String, &'static str, String), usize> = BTreeMap::new();
    let mut seen: BTreeSet<(String, usize, String, &'static str)> = BTreeSet::new();
    for r in &out.refs {
        let target = w.def(r.target);
        let Some(target_key) = &target.key else { continue };
        let from_key = r.from.and_then(|f| w.def(f).key.clone());
        let file = w.file(r.file);
        let (line, column, offset) = file.pos(r.at);
        if !seen.insert((file.rel.clone(), offset, target_key.clone(), r.access.name())) {
            continue;
        }
        let module = module_id(w, r.module);
        let target_module = module_id(w, target.module);
        if target_module != module && !r.test {
            let kind = if r.access == Access::Type { "type" } else { "value" };
            let entry = edges.entry((module.clone(), target_module.clone(), kind, file.rel.clone())).or_insert(line);
            *entry = (*entry).min(line);
        }
        let mut text = String::new();
        let mut rec = Record::new(&mut text);
        rec.str("target", target_key)
            .opt("from", from_key.as_deref())
            .str("module", &module)
            .str("file", &file.rel)
            .num("line", line)
            .num("column", column)
            .str("access", r.access.name())
            .bool("inFunction", true)
            .bool("inDecorator", false)
            .bool("onLocal", r.on_local)
            .bool("jsx", false)
            .bool("handedOver", r.handed)
            .raw("platforms", "[null]");
        if r.owned {
            rec.bool("owned", true);
        }
        if r.test {
            rec.bool("test", true);
        }
        rec.end();
        refs.push((file.rel.clone(), offset, target_key.clone(), text));
    }
    refs.sort();
    push_lines(&mut s, refs.into_iter().map(|r| r.3));

    // Imports: the module edges references make, and `use` of other packages.
    for u in &w.uses {
        if !w.emits(u.module, u.file) || w.module(u.module).test {
            continue;
        }
        let Some((first, _)) = u.path.first() else { continue };
        if u.leading || !matches!(first.as_str(), "crate" | "self" | "super") {
            if let First::External(package) = w.resolve_first(u.module, first, Ns::Type, u.leading) {
                let module = module_id(w, u.module);
                let entry = edges
                    .entry((module, format!("package:{package}"), "value", w.file(u.file).rel.clone()))
                    .or_insert(u.line);
                *entry = (*entry).min(u.line);
            }
        }
    }
    s.push_str("],\"imports\":[\n");
    let mut lines = vec![];
    for ((from, to, kind, file), line) in edges {
        let specifier = to.strip_prefix("package:").unwrap_or(&to).to_string();
        let mut r = String::new();
        Record::new(&mut r)
            .str("from", &from)
            .str("to", &to)
            .str("kind", kind)
            .bool("reexport", false)
            .str("specifier", &specifier)
            .str("file", &file)
            .num("line", line)
            .raw("platforms", "[null]")
            .end();
        lines.push(r);
    }
    push_lines(&mut s, lines.into_iter());

    s.push_str("],\"diagnostics\":[\n");
    let mut diagnostics = w.diagnostics.clone();
    if w.stats.item_macros > 0 {
        diagnostics.push(format!(
            "rust: {} macro call(s) at item level are not expanded; the items they declare are not in the model",
            w.stats.item_macros
        ));
    }
    let lines: Vec<String> = diagnostics
        .iter()
        .map(|d| {
            let mut r = String::new();
            json::string(&mut r, d);
            r
        })
        .collect();
    push_lines(&mut s, lines.into_iter());
    s.push_str("]}\n");
    s
}

fn push_lines(s: &mut String, lines: impl Iterator<Item = String>) {
    let lines: Vec<String> = lines.collect();
    for (i, line) in lines.iter().enumerate() {
        s.push_str(line);
        if i + 1 < lines.len() {
            s.push(',');
        }
        s.push('\n');
    }
}

/// For measuring against an oracle: resolved name pairs, the positions of the model's items, and the line ranges
/// of the code that was walked, as tab-separated lines.
pub fn measure(w: &World, out: &Out) -> String {
    let mut s = String::new();
    let mut pairs = BTreeSet::new();
    for p in &out.pairs {
        let def = w.def(p.target);
        let (l, c, _) = w.file(p.file).pos(p.at);
        let df = w.file(def.file);
        let (dl, dc, _) = df.pos(def.at);
        pairs.insert((w.file(p.file).rel.clone(), l, c, df.rel.clone(), dl, dc, p.kind));
    }
    for (a, b, c, d, e, f, k) in pairs {
        s.push_str(&format!("P\t{a}\t{b}\t{c}\t{d}\t{e}\t{f}\t{k}\n"));
    }
    for (_, d) in w.all_defs() {
        if d.key.is_some() && d.kind != Kind::Mod {
            let f = w.file(d.file);
            let (l, c, _) = f.pos(d.at);
            s.push_str(&format!("D\t{}\t{l}\t{c}\n", f.rel));
        }
    }
    for (m, module) in w.modules() {
        for (file, item) in &module.items {
            if !w.emits(m, *file) || module.test {
                continue;
            }
            let attrs = attrs_of(Src::Item(item));
            if w.cfg_test(*file, attrs) {
                continue;
            }
            let f = w.file(*file);
            let span = item.span();
            let tag = if matches!(item, Item::Use(_)) { "U" } else { "R" };
            s.push_str(&format!("{tag}\t{}\t{}\t{}\n", f.rel, f.line(f.byte(span)), f.line(f.byte_end(span))));
        }
    }
    s
}
