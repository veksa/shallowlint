//! References: every name in the code that points at an item of the repository, with how it is used. Paths are
//! resolved through the module tree; members (`a.b`, `a.m()`) through the receiver's type, inferred from
//! declarations, parameters, `let` annotations, constructors, field and return types and the std tables. A member
//! of a receiver whose type is not known is left out rather than guessed.

use std::collections::HashMap;

use proc_macro2::{Ident, TokenStream, TokenTree};
use syn::ext::IdentExt;
use syn::parse::{discouraged::Speculative, ParseStream, Parser};
use syn::spanned::Spanned;
use syn::{Block, Expr, FnArg, Item, Member, Pat, ReturnType, Stmt, Token};

use crate::tree::{DefId, FileId, Kind, ModId, Ns, Src, World};
use crate::types::{self, closure_params, deref, element, std_kind, std_method, Std, Ty};

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Access {
    Read,
    Write,
    Mutate,
    Call,
    Type,
}

impl Access {
    pub fn name(self) -> &'static str {
        match self {
            Access::Read => "read",
            Access::Write => "write",
            Access::Mutate => "mutate",
            Access::Call => "call",
            Access::Type => "type",
        }
    }
}

pub struct RefRec {
    pub target: DefId,
    pub from: Option<DefId>,
    pub module: ModId,
    pub file: FileId,
    pub at: usize,
    pub access: Access,
    pub on_local: bool,
    /// The access lands on a value the function holds by value: a binding it owns outright (a struct literal, a
    /// clone, a constructor's result) or a by-value parameter. Its writes build the function's own copy.
    pub owned: bool,
    pub handed: bool,
    /// Made by the code of a `#[cfg(test)]` module: a test's use, which keeps nothing alive.
    pub test: bool,
}

/// What the place an access lands on starts from.
#[derive(Clone, Copy, PartialEq, Eq)]
enum Root {
    /// Another object's state, or nothing the function holds.
    Elsewhere,
    /// A local the function owns, or a field of `self`: its own state.
    Local,
    /// A value the function holds by value: its own copy.
    Owned,
}

/// A resolved name, for measuring against an oracle: where it is and what it names.
pub struct Pair {
    pub file: FileId,
    pub at: usize,
    pub target: DefId,
    pub kind: char,
}

#[derive(Default)]
pub struct Out {
    pub refs: Vec<RefRec>,
    pub pairs: Vec<Pair>,
    pub unknown_receivers: usize,
    pub resolved_members: usize,
}

#[derive(Clone)]
struct Local {
    ty: Ty,
    owned: bool,
    /// Held by value: bound from a struct literal, a clone or a constructor, or a by-value parameter.
    value: bool,
}

pub struct Walker<'w> {
    w: &'w World,
    pub out: Out,
    module: ModId,
    file: FileId,
    emit: bool,
    /// The module walked is a `#[cfg(test)]` one.
    test: bool,
    from: Option<DefId>,
    self_ty: Option<Ty>,
    self_def: Option<DefId>,
    generics: Vec<HashMap<String, Ty>>,
    scopes: Vec<HashMap<String, Local>>,
    local_uses: Vec<HashMap<String, Vec<DefId>>>,
    hint: Option<Vec<Ty>>,
    keyed: HashMap<(FileId, usize), DefId>,
    /// The binding being made holds its value by value: a `let` of a literal, clone or call, a by-value parameter.
    binding_value: bool,
}

/// Substitution of generic parameters, and what `Self` is, when lowering a type declared elsewhere.
struct Env<'a> {
    module: ModId,
    subst: &'a HashMap<String, Ty>,
    self_ty: Option<&'a Ty>,
}

fn segments(path: &syn::Path) -> Vec<String> {
    path.segments.iter().map(|s| s.ident.to_string()).collect()
}

fn is_fn_trait(name: &str) -> bool {
    matches!(name, "Fn" | "FnMut" | "FnOnce" | "AsyncFn" | "AsyncFnMut" | "AsyncFnOnce")
}

/// Methods whose result borrows from the receiver: a local holding it is not the function's own value.
fn borrows(name: &str) -> bool {
    matches!(
        name,
        "get"
            | "get_mut"
            | "iter_mut"
            | "first"
            | "last"
            | "first_mut"
            | "last_mut"
            | "entry"
            | "or_insert"
            | "or_insert_with"
            | "or_default"
            | "as_mut"
            | "as_ref"
            | "borrow"
            | "borrow_mut"
            | "lock"
            | "read"
            | "write"
            | "deref"
            | "deref_mut"
            | "values_mut"
            | "peek"
            | "peek_mut"
            | "front"
            | "back"
            | "front_mut"
            | "back_mut"
            | "find"
            | "as_deref"
            | "as_deref_mut"
            | "try_lock"
            | "blocking_lock"
            | "get_or_insert_with"
            | "load"
    )
}

impl<'w> Walker<'w> {
    pub fn new(w: &'w World) -> Walker<'w> {
        Walker {
            w,
            out: Out::default(),
            module: 0,
            file: 0,
            emit: false,
            test: false,
            from: None,
            self_ty: None,
            self_def: None,
            generics: vec![],
            scopes: vec![],
            local_uses: vec![],
            hint: None,
            binding_value: false,
            keyed: w
                .all_defs()
                .filter(|(_, d)| d.key.is_some() && d.kind != Kind::Mod)
                .map(|(i, d)| ((d.file, d.at), i))
                .collect(),
        }
    }

    fn at(&self, span: proc_macro2::Span) -> usize {
        self.w.file(self.file).byte(span)
    }

    fn rec(&mut self, target: DefId, at: usize, access: Access, on_local: bool, handed: bool, kind: char) {
        let root = if on_local { Root::Local } else { Root::Elsewhere };
        self.rec_at(target, at, access, root, handed, kind);
    }

    fn rec_at(&mut self, target: DefId, at: usize, access: Access, root: Root, handed: bool, kind: char) {
        let def = self.w.def(target);
        if def.kind == Kind::Mod {
            return;
        }
        if self.w.emits(self.module, self.file) {
            self.out.pairs.push(Pair { file: self.file, at, target, kind });
        }
        if self.emit && def.key.is_some() {
            self.out.refs.push(RefRec {
                target,
                from: self.from,
                module: self.module,
                file: self.file,
                at,
                access,
                on_local: root != Root::Elsewhere,
                owned: root == Root::Owned,
                handed,
                test: self.test,
            });
        }
    }

    // ---- items ----

    /// Walks the items of a module, recording their references: the model holds those of its own items, and what a
    /// generated file uses is in use.
    pub fn walk_module(&mut self, module: ModId) {
        let items = self.w.module(module).items.clone();
        for (file, item) in items {
            if !self.w.owns(module, file) {
                continue;
            }
            self.module = module;
            self.file = file;
            self.emit = true;
            self.test = self.w.module(module).test;
            self.item(item);
        }
    }

    fn def_at(&self, file: FileId, at: usize) -> Option<DefId> {
        self.keyed.get(&(file, at)).copied()
    }

    fn reset(&mut self) {
        self.from = None;
        self.self_ty = None;
        self.self_def = None;
        self.generics.clear();
        self.scopes.clear();
        self.local_uses.clear();
        self.hint = None;
    }

    pub fn item(&mut self, item: &'static Item) {
        self.reset();
        match item {
            Item::Fn(f) => {
                if !self.test && (self.w.cfg_test(self.file, &f.attrs) || self.w.test_fn(self.file, &f.attrs)) {
                    // A test function or a `#[cfg(test)]` helper outside a test module: not in the model, but what
                    // it calls is used by a test.
                    self.test = true;
                    self.from = None;
                    self.walk_fn(&f.sig, Some(&f.block));
                    self.test = false;
                    return;
                }
                self.from = self.lookup_def(f.sig.ident.span());
                self.walk_fn(&f.sig, Some(&f.block));
            }
            Item::Struct(s) => {
                if self.w.cfg_test(self.file, &s.attrs) {
                    return;
                }
                let me = self.lookup_def(s.ident.span());
                self.self_def = me;
                self.self_ty = me.map(|d| Ty::Adt(d, vec![]));
                self.push_generics(&s.generics);
                for f in s.fields.iter() {
                    let at = match &f.ident {
                        Some(i) => self.at(i.span()),
                        None => self.at(f.span()),
                    };
                    self.from = self.def_at(self.file, at).or(me);
                    self.lower(&f.ty, true);
                }
            }
            Item::Union(u) => {
                let me = self.lookup_def(u.ident.span());
                self.push_generics(&u.generics);
                for f in u.fields.named.iter() {
                    self.from = f.ident.as_ref().and_then(|i| self.lookup_def(i.span())).or(me);
                    self.lower(&f.ty, true);
                }
            }
            Item::Enum(e) => {
                if self.w.cfg_test(self.file, &e.attrs) {
                    return;
                }
                let me = self.lookup_def(e.ident.span());
                self.self_def = me;
                self.self_ty = me.map(|d| Ty::Adt(d, vec![]));
                self.push_generics(&e.generics);
                for v in &e.variants {
                    self.from = self.lookup_def(v.ident.span()).or(me);
                    for f in v.fields.iter() {
                        self.lower(&f.ty, true);
                    }
                    if let Some((_, d)) = &v.discriminant {
                        self.expr(d, Access::Read);
                    }
                }
            }
            Item::Trait(t) => {
                if self.w.cfg_test(self.file, &t.attrs) {
                    return;
                }
                let me = self.lookup_def(t.ident.span());
                self.from = me;
                self.self_def = me;
                self.self_ty = me.map(|d| Ty::Dyn(vec![d]));
                self.push_generics(&t.generics);
                for bound in &t.supertraits {
                    self.bound(bound, true);
                }
                for ti in &t.items {
                    match ti {
                        syn::TraitItem::Fn(f) if !self.w.cfg_test(self.file, &f.attrs) => {
                            self.from = self.lookup_def(f.sig.ident.span()).or(me);
                            self.scopes.clear();
                            self.walk_fn(&f.sig, f.default.as_ref());
                        }
                        syn::TraitItem::Const(c) => {
                            self.from = self.lookup_def(c.ident.span()).or(me);
                            self.lower(&c.ty, true);
                            if let Some((_, e)) = &c.default {
                                self.expr(e, Access::Read);
                            }
                        }
                        syn::TraitItem::Type(ty) => {
                            for b in &ty.bounds {
                                self.bound(b, true);
                            }
                        }
                        syn::TraitItem::Macro(m) if !self.w.cfg_test(self.file, &m.attrs) => {
                            self.from = me;
                            self.mac(&m.mac);
                        }
                        _ => {}
                    }
                }
            }
            Item::Type(t) => {
                self.from = self.lookup_def(t.ident.span());
                self.push_generics(&t.generics);
                self.lower(&t.ty, true);
            }
            Item::Const(c) => {
                if self.w.cfg_test(self.file, &c.attrs) {
                    return;
                }
                self.from = self.lookup_def(c.ident.span());
                let ty = self.lower(&c.ty, true);
                self.hint_for(&ty);
                self.expr(&c.expr, Access::Read);
            }
            Item::Static(s) => {
                if self.w.cfg_test(self.file, &s.attrs) {
                    return;
                }
                self.from = self.lookup_def(s.ident.span());
                self.lower(&s.ty, true);
                self.expr(&s.expr, Access::Read);
            }
            Item::Impl(i) => {
                if self.w.cfg_test(self.file, &i.attrs) {
                    return;
                }
                self.walk_impl(i);
            }
            // The items it declares are not in the model, but the module's use of what it names is.
            Item::Macro(m) => {
                self.test |= self.w.cfg_test(self.file, &m.attrs);
                self.mac(&m.mac);
            }
            _ => {}
        }
    }

    fn lookup_def(&self, span: proc_macro2::Span) -> Option<DefId> {
        self.def_at(self.file, self.at(span))
    }

    fn walk_impl(&mut self, i: &'static syn::ItemImpl) {
        self.push_generics(&i.generics);
        let self_ty = self.lower(&i.self_ty, true);
        let self_def = match deref(&self_ty) {
            Ty::Adt(d, _) => Some(d),
            Ty::Dyn(ts) => ts.first().copied(),
            _ => None,
        };
        if let Some((_, path, _)) = &i.trait_ {
            self.trait_path(path, true);
        }
        let generics = self.generics.clone();
        for ii in &i.items {
            self.generics = generics.clone();
            self.scopes.clear();
            self.local_uses.clear();
            self.self_ty = Some(self_ty.clone());
            self.self_def = self_def;
            match ii {
                syn::ImplItem::Fn(f) => {
                    if !self.test && (self.w.cfg_test(self.file, &f.attrs) || self.w.test_fn(self.file, &f.attrs)) {
                        self.test = true;
                        self.from = None;
                        self.walk_fn(&f.sig, Some(&f.block));
                        self.test = false;
                        continue;
                    }
                    self.from = self.lookup_def(f.sig.ident.span());
                    self.walk_fn(&f.sig, Some(&f.block));
                }
                syn::ImplItem::Const(c) => {
                    self.from = self.lookup_def(c.ident.span());
                    self.lower(&c.ty, true);
                    self.expr(&c.expr, Access::Read);
                }
                syn::ImplItem::Type(t) => {
                    self.from = None;
                    self.lower(&t.ty, true);
                }
                syn::ImplItem::Macro(m) if !self.w.cfg_test(self.file, &m.attrs) => {
                    self.from = self_def;
                    self.mac(&m.mac);
                }
                _ => {}
            }
        }
    }

    fn walk_fn(&mut self, sig: &'static syn::Signature, body: Option<&'static Block>) {
        self.push_generics(&sig.generics);
        self.scopes.push(HashMap::new());
        for input in &sig.inputs {
            match input {
                FnArg::Receiver(r) => {
                    let ty = self.lower(&r.ty, false);
                    self.bind_local("self", ty, false);
                }
                FnArg::Typed(pt) => {
                    let ty = self.lower(&pt.ty, true);
                    // A parameter taken by value, a type of the repository itself rather than a reference or a
                    // shared pointer to one, is the function's own copy.
                    let by_value =
                        !matches!(&*pt.ty, syn::Type::Reference(_) | syn::Type::Ptr(_)) && matches!(ty, Ty::Adt(..));
                    self.binding_value = by_value;
                    self.pat(&pt.pat, &ty, by_value);
                    self.binding_value = false;
                }
            }
        }
        if let ReturnType::Type(_, ty) = &sig.output {
            self.lower(ty, true);
        }
        if let Some(b) = body {
            self.block(b);
        }
        self.scopes.pop();
        self.generics.pop();
    }

    // ---- generics and types ----

    fn push_generics(&mut self, generics: &'static syn::Generics) {
        let env = self.generic_env(generics, true);
        self.generics.push(env);
    }

    fn generic_env(&mut self, generics: &'static syn::Generics, record: bool) -> HashMap<String, Ty> {
        let mut env: HashMap<String, Ty> = HashMap::new();
        for p in generics.type_params() {
            env.insert(p.ident.to_string(), Ty::Unknown);
        }
        // Bounds are lowered with the parameters known, so `F: Fn(&T)` sees `T` as a parameter.
        self.generics.push(env.clone());
        let mut bounds: Vec<(String, &syn::TypeParamBound)> = vec![];
        for p in generics.type_params() {
            for b in &p.bounds {
                bounds.push((p.ident.to_string(), b));
            }
        }
        if let Some(wc) = &generics.where_clause {
            for pred in &wc.predicates {
                if let syn::WherePredicate::Type(pt) = pred {
                    if let syn::Type::Path(tp) = &pt.bounded_ty {
                        if let Some(ident) = tp.path.get_ident() {
                            for b in &pt.bounds {
                                bounds.push((ident.to_string(), b));
                            }
                            continue;
                        }
                    }
                    self.lower(&pt.bounded_ty, record);
                    for b in &pt.bounds {
                        self.bound(b, record);
                    }
                }
            }
        }
        for (name, b) in bounds {
            let ty = self.bound(b, record);
            let entry = env.entry(name).or_insert(Ty::Unknown);
            *entry = merge_bound(entry.clone(), ty);
        }
        self.generics.pop();
        env
    }

    fn bound(&mut self, b: &'static syn::TypeParamBound, record: bool) -> Ty {
        match b {
            syn::TypeParamBound::Trait(tb) => self.trait_path(&tb.path, record),
            _ => Ty::Unknown,
        }
    }

    /// A trait in a bound or an impl header: `Dyn` of it, or `Fn` for the closure traits.
    fn trait_path(&mut self, path: &'static syn::Path, record: bool) -> Ty {
        let last = path.segments.last().unwrap();
        if is_fn_trait(&last.ident.to_string()) {
            if let syn::PathArguments::Parenthesized(args) = &last.arguments {
                let params: Vec<Ty> = args.inputs.iter().map(|t| self.lower(t, record)).collect();
                let ret = match &args.output {
                    ReturnType::Type(_, t) => self.lower(t, record),
                    ReturnType::Default => Ty::Unknown,
                };
                return Ty::Fn(params, Box::new(ret));
            }
        }
        self.generic_args(&last.arguments, record);
        let defs = self.resolve(path, Ns::Type);
        let traits: Vec<DefId> = defs.into_iter().filter(|d| self.w.def(*d).kind == Kind::Trait).collect();
        if record {
            let at = self.at(last.ident.span());
            for t in &traits {
                self.rec(*t, at, Access::Type, false, false, 't');
            }
        }
        if traits.is_empty() {
            Ty::Unknown
        } else {
            Ty::Dyn(traits)
        }
    }

    fn generic_args(&mut self, args: &'static syn::PathArguments, record: bool) -> Vec<Ty> {
        match args {
            syn::PathArguments::AngleBracketed(a) => a
                .args
                .iter()
                .filter_map(|g| match g {
                    syn::GenericArgument::Type(t) => Some(self.lower(t, record)),
                    syn::GenericArgument::AssocType(at) => {
                        self.lower(&at.ty, record);
                        None
                    }
                    syn::GenericArgument::Constraint(c) => {
                        for b in &c.bounds {
                            self.bound(b, record);
                        }
                        None
                    }
                    _ => None,
                })
                .collect(),
            syn::PathArguments::Parenthesized(p) => {
                for t in &p.inputs {
                    self.lower(t, record);
                }
                if let ReturnType::Type(_, t) = &p.output {
                    self.lower(t, record);
                }
                vec![]
            }
            syn::PathArguments::None => vec![],
        }
    }

    fn generic(&self, name: &str) -> Option<Ty> {
        self.generics.iter().rev().find_map(|g| g.get(name).cloned())
    }

    /// Lowers a type written in the code being walked, recording the items it names when `record`.
    pub fn lower(&mut self, ty: &'static syn::Type, record: bool) -> Ty {
        match ty {
            syn::Type::Path(tp) => {
                if let Some(q) = &tp.qself {
                    self.lower(&q.ty, record);
                    self.generic_args(&tp.path.segments.last().unwrap().arguments, record);
                    return Ty::Unknown;
                }
                let path = &tp.path;
                let last = path.segments.last().unwrap();
                let name = last.ident.to_string();
                if path.segments.len() == 1 {
                    if let Some(t) = self.generic(&name) {
                        return t;
                    }
                    if name == "Self" {
                        return self.self_ty.clone().unwrap_or(Ty::Unknown);
                    }
                }
                if path.segments.len() >= 2 && path.segments[0].ident == "Self" {
                    return Ty::Unknown;
                }
                if is_fn_trait(&name) && matches!(last.arguments, syn::PathArguments::Parenthesized(_)) {
                    return self.trait_path(path, record);
                }
                let args = self.generic_args(&last.arguments, record);
                let defs = self.resolve(path, Ns::Type);
                if record {
                    let at = self.at(last.ident.span());
                    for d in &defs {
                        self.rec(*d, at, Access::Type, false, false, 't');
                    }
                }
                if let Some(def) = defs.first() {
                    return self.adt(*def, args);
                }
                match std_kind(&name) {
                    Some(kind) => Ty::Std(kind, args),
                    None => Ty::Unknown,
                }
            }
            syn::Type::Reference(r) => self.lower(&r.elem, record),
            syn::Type::Ptr(p) => self.lower(&p.elem, record),
            syn::Type::Paren(p) => self.lower(&p.elem, record),
            syn::Type::Group(g) => self.lower(&g.elem, record),
            syn::Type::Tuple(t) => Ty::Tuple(t.elems.iter().map(|e| self.lower(e, record)).collect()),
            syn::Type::Slice(s) => Ty::Std(Std::Seq, vec![self.lower(&s.elem, record)]),
            syn::Type::Array(a) => {
                let t = self.lower(&a.elem, record);
                if record {
                    self.expr(&a.len, Access::Read);
                }
                Ty::Std(Std::Seq, vec![t])
            }
            syn::Type::TraitObject(t) => self.bounds(t.bounds.iter(), record),
            syn::Type::ImplTrait(t) => self.bounds(t.bounds.iter(), record),
            syn::Type::BareFn(f) => {
                let params = f.inputs.iter().map(|a| self.lower(&a.ty, record)).collect();
                let ret = match &f.output {
                    ReturnType::Type(_, t) => self.lower(t, record),
                    ReturnType::Default => Ty::Unknown,
                };
                Ty::Fn(params, Box::new(ret))
            }
            _ => Ty::Unknown,
        }
    }

    fn bounds(&mut self, bounds: impl Iterator<Item = &'static syn::TypeParamBound>, record: bool) -> Ty {
        let mut out = Ty::Unknown;
        for b in bounds {
            let t = self.bound(b, record);
            out = merge_bound(out, t);
        }
        out
    }

    fn adt(&mut self, def: DefId, args: Vec<Ty>) -> Ty {
        let d = self.w.def(def);
        match d.kind {
            Kind::Struct | Kind::Enum | Kind::Union => Ty::Adt(def, args),
            Kind::Trait => Ty::Dyn(vec![def]),
            Kind::Alias => {
                let Src::Item(Item::Type(alias)) = d.src else { return Ty::Unknown };
                let mut subst = HashMap::new();
                for (i, p) in alias.generics.type_params().enumerate() {
                    subst.insert(p.ident.to_string(), args.get(i).cloned().unwrap_or(Ty::Unknown));
                }
                lower_in(self.w, &Env { module: d.module, subst: &subst, self_ty: None }, &alias.ty, 0)
            }
            _ => Ty::Unknown,
        }
    }

    // ---- names ----

    /// Resolves a path of the code being walked: `use` declarations inside the function first, then the module.
    fn resolve(&self, path: &syn::Path, ns: Ns) -> Vec<DefId> {
        let segs = segments(path);
        self.resolve_segs(&segs, path.leading_colon.is_some(), ns)
    }

    fn resolve_segs(&self, segs: &[String], leading: bool, ns: Ns) -> Vec<DefId> {
        if segs.is_empty() {
            return vec![];
        }
        if !leading {
            for scope in self.local_uses.iter().rev() {
                if let Some(defs) = scope.get(&segs[0]) {
                    if segs.len() == 1 {
                        let wanted: Vec<DefId> =
                            defs.iter().copied().filter(|d| ns_of(self.w.def(*d).kind, ns)).collect();
                        if !wanted.is_empty() {
                            return wanted;
                        }
                    } else {
                        for d in defs {
                            let def = self.w.def(*d);
                            if def.kind == Kind::Mod {
                                let mut rest = vec!["self".to_string()];
                                rest.extend_from_slice(&segs[1..]);
                                return self.w.resolve_path(def.target.unwrap(), false, &rest, ns);
                            }
                            if def.kind == Kind::Enum && segs.len() == 2 {
                                if let Some(info) = self.w.type_info(*d) {
                                    let v: Vec<DefId> = info
                                        .variants
                                        .iter()
                                        .copied()
                                        .filter(|v| self.w.def(*v).name == segs[1])
                                        .collect();
                                    if !v.is_empty() {
                                        return v;
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
        self.w.resolve_path(self.module, leading, segs, ns)
    }

    /// The types a path passes through before its last segment: `Role` in `Role::Client`, `TileStatus` in
    /// `super::TileStatus::Live`.
    fn prefix_refs(&mut self, path: &syn::Path, acc: Access) {
        let segs = segments(path);
        for i in 1..segs.len() {
            let name = &segs[i - 1];
            if matches!(name.as_str(), "crate" | "self" | "super" | "Self") || (i == 1 && self.generic(name).is_some())
            {
                continue;
            }
            let at = self.at(path.segments[i - 1].ident.span());
            for d in self.resolve_segs(&segs[..i], path.leading_colon.is_some(), Ns::Type) {
                if matches!(self.w.def(d).kind, Kind::Struct | Kind::Enum | Kind::Union | Kind::Trait | Kind::Alias) {
                    self.rec(d, at, acc, false, false, 'p');
                }
            }
        }
    }

    fn local(&self, name: &str) -> Option<&Local> {
        self.scopes.iter().rev().find_map(|s| s.get(name))
    }

    fn bind_local(&mut self, name: &str, ty: Ty, owned: bool) {
        if self.scopes.is_empty() {
            self.scopes.push(HashMap::new());
        }
        let value = owned && self.binding_value;
        self.scopes.last_mut().unwrap().insert(name.to_string(), Local { ty, owned, value });
    }

    fn push(&mut self) {
        self.scopes.push(HashMap::new());
        self.local_uses.push(HashMap::new());
    }

    fn pop(&mut self) {
        self.scopes.pop();
        self.local_uses.pop();
    }

    // ---- members ----

    fn subst_of(&self, generics: &syn::Generics, args: &[Ty]) -> HashMap<String, Ty> {
        generics
            .type_params()
            .enumerate()
            .map(|(i, p)| (p.ident.to_string(), args.get(i).cloned().unwrap_or(Ty::Unknown)))
            .collect()
    }

    fn type_generics(&self, def: DefId) -> Option<&'static syn::Generics> {
        match self.w.def(def).src {
            Src::Item(Item::Struct(s)) => Some(&s.generics),
            Src::Item(Item::Enum(e)) => Some(&e.generics),
            Src::Item(Item::Union(u)) => Some(&u.generics),
            _ => None,
        }
    }

    /// The field of a struct by name, and its type for the receiver's generic arguments.
    fn field_of(&self, base: &Ty, name: &str) -> Option<(DefId, Ty)> {
        let Ty::Adt(def, args) = deref(base) else { return None };
        let info = self.w.type_info(def)?;
        let field = info.fields.iter().copied().find(|f| self.w.def(*f).name == name)?;
        let Src::Field(f) = self.w.def(field).src else { return Some((field, Ty::Unknown)) };
        let subst = self.type_generics(def).map(|g| self.subst_of(g, &args)).unwrap_or_default();
        let self_ty = Ty::Adt(def, args.clone());
        let ty = lower_in(
            self.w,
            &Env { module: self.w.def(field).module, subst: &subst, self_ty: Some(&self_ty) },
            &f.ty,
            0,
        );
        Some((field, ty))
    }

    /// Methods (and associated constants) a receiver of this type has under a name.
    fn members_of(&self, recv: &Ty, name: &str) -> Vec<DefId> {
        match deref(recv) {
            Ty::Adt(def, _) => self.w.assoc(def, name),
            Ty::Dyn(traits) => {
                let mut out = vec![];
                for t in traits {
                    for d in self.w.assoc(t, name) {
                        if !out.contains(&d) {
                            out.push(d);
                        }
                    }
                }
                out
            }
            _ => vec![],
        }
    }

    /// Substitution for an impl's generics from the receiver: `impl<T> Foo<T>` called on `Foo<Bar>` has T = Bar.
    fn impl_subst(&self, imp: &syn::ItemImpl, recv: &Ty) -> HashMap<String, Ty> {
        let mut subst: HashMap<String, Ty> =
            imp.generics.type_params().map(|p| (p.ident.to_string(), Ty::Unknown)).collect();
        if let (syn::Type::Path(tp), Ty::Adt(_, args)) = (&*imp.self_ty, deref(recv)) {
            if let Some(last) = tp.path.segments.last() {
                if let syn::PathArguments::AngleBracketed(a) = &last.arguments {
                    let mut i = 0;
                    for g in &a.args {
                        if let syn::GenericArgument::Type(syn::Type::Path(p)) = g {
                            if let Some(ident) = p.path.get_ident() {
                                if subst.contains_key(&ident.to_string()) {
                                    subst.insert(ident.to_string(), args.get(i).cloned().unwrap_or(Ty::Unknown));
                                }
                            }
                        }
                        if matches!(g, syn::GenericArgument::Type(_)) {
                            i += 1;
                        }
                    }
                }
            }
        }
        subst
    }

    /// The signature of a function or method, and how to lower its types for this receiver.
    fn sig_of(
        &self,
        def: DefId,
        recv: Option<&Ty>,
    ) -> Option<(&'static syn::Signature, HashMap<String, Ty>, Option<Ty>)> {
        let d = self.w.def(def);
        match d.src {
            Src::Item(Item::Fn(f)) => Some((&f.sig, HashMap::new(), None)),
            Src::ImplFn(f, imp) => {
                let self_ty = recv.map(deref).filter(|t| !t.is_unknown()).unwrap_or_else(|| {
                    self.w
                        .impls
                        .iter()
                        .find(|i| std::ptr::eq(i.item, imp))
                        .and_then(|i| i.target)
                        .map(|t| Ty::Adt(t, vec![]))
                        .unwrap_or(Ty::Unknown)
                });
                let subst = self.impl_subst(imp, &self_ty);
                Some((&f.sig, subst, Some(self_ty)))
            }
            Src::TraitFn(f, _) => Some((&f.sig, HashMap::new(), recv.map(deref))),
            _ => None,
        }
    }

    /// What calling an item gives.
    fn call_result(&self, def: DefId, recv: Option<&Ty>) -> Ty {
        let d = self.w.def(def);
        match d.kind {
            Kind::Struct => return Ty::Adt(def, vec![]),
            Kind::Variant => return d.parent.map(|p| Ty::Adt(p, vec![])).unwrap_or(Ty::Unknown),
            _ => {}
        }
        let Some((sig, mut subst, self_ty)) = self.sig_of(def, recv) else { return Ty::Unknown };
        let ReturnType::Type(_, ty) = &sig.output else { return Ty::Unknown };
        for p in sig.generics.type_params() {
            subst.entry(p.ident.to_string()).or_insert(Ty::Unknown);
        }
        lower_in(self.w, &Env { module: d.module, subst: &subst, self_ty: self_ty.as_ref() }, ty, 0)
    }

    /// Parameter types of a function or method (without the receiver), for closures passed to it.
    fn param_types(&self, def: DefId, recv: Option<&Ty>) -> Vec<Ty> {
        let Some((sig, mut subst, self_ty)) = self.sig_of(def, recv) else { return vec![] };
        let module = self.w.def(def).module;
        // Generic parameters stand for their Fn bound, if they have one.
        for p in sig.generics.type_params() {
            let mut t = Ty::Unknown;
            for b in &p.bounds {
                if let syn::TypeParamBound::Trait(tb) = b {
                    t = merge_bound(t, fn_bound(self.w, module, &subst, self_ty.as_ref(), &tb.path));
                }
            }
            subst.insert(p.ident.to_string(), t);
        }
        if let Some(wc) = &sig.generics.where_clause {
            for pred in &wc.predicates {
                if let syn::WherePredicate::Type(pt) = pred {
                    if let syn::Type::Path(tp) = &pt.bounded_ty {
                        if let Some(ident) = tp.path.get_ident() {
                            for b in &pt.bounds {
                                if let syn::TypeParamBound::Trait(tb) = b {
                                    let t = fn_bound(self.w, module, &subst, self_ty.as_ref(), &tb.path);
                                    let entry = subst.entry(ident.to_string()).or_insert(Ty::Unknown);
                                    *entry = merge_bound(entry.clone(), t);
                                }
                            }
                        }
                    }
                }
            }
        }
        sig.inputs
            .iter()
            .filter_map(|i| match i {
                FnArg::Typed(pt) => {
                    Some(lower_in(self.w, &Env { module, subst: &subst, self_ty: self_ty.as_ref() }, &pt.ty, 0))
                }
                FnArg::Receiver(_) => None,
            })
            .collect()
    }

    fn value_type(&self, def: DefId) -> Ty {
        let d = self.w.def(def);
        let ty: &syn::Type = match d.src {
            Src::Item(Item::Const(c)) => &c.ty,
            Src::Item(Item::Static(s)) => &s.ty,
            Src::ImplConst(c, _) => &c.ty,
            Src::TraitConst(c, _) => &c.ty,
            _ => return Ty::Unknown,
        };
        lower_in(self.w, &Env { module: d.module, subst: &HashMap::new(), self_ty: None }, ty, 0)
    }

    fn hint_for(&mut self, ty: &Ty) {
        if let Ty::Fn(params, _) = ty {
            self.hint = Some(params.clone());
        }
    }

    // ---- bodies ----

    fn block(&mut self, b: &'static Block) -> Ty {
        self.push();
        let mut last = Ty::Unknown;
        for s in &b.stmts {
            last = self.stmt(s);
        }
        self.pop();
        last
    }

    fn stmt(&mut self, s: &'static Stmt) -> Ty {
        match s {
            Stmt::Local(l) => {
                let (pat, annotated) = match &l.pat {
                    Pat::Type(pt) => (&*pt.pat, Some(&*pt.ty)),
                    p => (p, None),
                };
                let declared = annotated.map(|t| self.lower(t, true));
                if let Some(d) = &declared {
                    self.hint_for(d);
                }
                let mut owned = false;
                let mut ty = Ty::Unknown;
                if let Some(init) = &l.init {
                    ty = self.expr(&init.expr, Access::Read);
                    owned = owns(&init.expr) && !matches!(ty, Ty::Guard(_));
                    if let Some((_, diverge)) = &init.diverge {
                        self.expr(diverge, Access::Read);
                    }
                }
                self.hint = None;
                let ty = match declared {
                    Some(d) if !d.is_unknown() => d,
                    _ => ty,
                };
                self.binding_value = owned && l.init.as_ref().is_some_and(|init| holds_value(&init.expr));
                self.pat(pat, &ty, owned);
                self.binding_value = false;
                Ty::Unknown
            }
            Stmt::Item(item) => {
                match item {
                    Item::Use(u) => self.local_use(u),
                    Item::Fn(f) => {
                        let saved = std::mem::take(&mut self.scopes);
                        self.walk_fn(&f.sig, Some(&f.block));
                        self.scopes = saved;
                    }
                    Item::Const(c) => {
                        self.lower(&c.ty, true);
                        self.expr(&c.expr, Access::Read);
                    }
                    Item::Static(st) => {
                        self.lower(&st.ty, true);
                        self.expr(&st.expr, Access::Read);
                    }
                    _ => {}
                }
                Ty::Unknown
            }
            Stmt::Expr(e, semi) => {
                let t = self.expr(e, Access::Read);
                if semi.is_some() {
                    Ty::Unknown
                } else {
                    t
                }
            }
            Stmt::Macro(m) => {
                self.mac(&m.mac);
                Ty::Unknown
            }
        }
    }

    fn local_use(&mut self, u: &'static syn::ItemUse) {
        let mut flat = vec![];
        flatten(&u.tree, &mut vec![], &mut flat);
        for (path, alias) in flat {
            let Some(alias) = alias else {
                // `use Enum::*` inside a function: bind the variants.
                for d in self.resolve_segs(&path, u.leading_colon.is_some(), Ns::Type) {
                    if self.w.def(d).kind == Kind::Enum {
                        if let Some(info) = self.w.type_info(d) {
                            for v in info.variants.clone() {
                                let name = self.w.def(v).name.clone();
                                if let Some(scope) = self.local_uses.last_mut() {
                                    scope.entry(name).or_default().push(v);
                                }
                            }
                        }
                    }
                }
                continue;
            };
            let mut defs = vec![];
            for ns in [Ns::Type, Ns::Value] {
                for d in self.resolve_segs(&path, u.leading_colon.is_some(), ns) {
                    if !defs.contains(&d) {
                        defs.push(d);
                    }
                }
            }
            if !defs.is_empty() {
                if self.local_uses.is_empty() {
                    self.local_uses.push(HashMap::new());
                }
                self.local_uses.last_mut().unwrap().insert(alias, defs);
            }
        }
    }

    pub fn expr(&mut self, e: &'static Expr, acc: Access) -> Ty {
        match e {
            Expr::Path(p) => self.path_expr(p, acc),
            Expr::Call(c) => self.call(c),
            Expr::MethodCall(m) => self.method_call(m, acc),
            Expr::Field(f) => {
                let base_acc =
                    if matches!(acc, Access::Write | Access::Mutate) { Access::Mutate } else { Access::Read };
                let base = self.expr(&f.base, base_acc);
                match &f.member {
                    Member::Named(ident) => {
                        let name = ident.to_string();
                        if let Some((field, ty)) = self.field_of(&base, &name) {
                            let root = self.write_root(acc, &f.base);
                            let at = self.at(ident.span());
                            self.out.resolved_members += 1;
                            self.rec_at(field, at, acc, root, false, 'f');
                            ty
                        } else {
                            if deref(&base).is_unknown() {
                                self.out.unknown_receivers += 1;
                            }
                            Ty::Unknown
                        }
                    }
                    Member::Unnamed(index) => {
                        let i = index.index as usize;
                        match deref(&base) {
                            Ty::Tuple(elems) => elems.get(i).cloned().unwrap_or(Ty::Unknown),
                            b @ Ty::Adt(..) => match self.field_of(&b, &i.to_string()) {
                                Some((field, ty)) => {
                                    let root = self.write_root(acc, &f.base);
                                    let at = self.at(index.span);
                                    self.rec_at(field, at, acc, root, false, 'f');
                                    ty
                                }
                                None => Ty::Unknown,
                            },
                            _ => Ty::Unknown,
                        }
                    }
                }
            }
            Expr::Assign(a) => {
                self.expr(&a.right, Access::Read);
                self.expr(&a.left, Access::Write);
                Ty::Unknown
            }
            Expr::Binary(b) => {
                use syn::BinOp::*;
                let compound = matches!(
                    b.op,
                    AddAssign(_)
                        | SubAssign(_)
                        | MulAssign(_)
                        | DivAssign(_)
                        | RemAssign(_)
                        | BitXorAssign(_)
                        | BitAndAssign(_)
                        | BitOrAssign(_)
                        | ShlAssign(_)
                        | ShrAssign(_)
                );
                self.expr(&b.right, Access::Read);
                let left = self.expr(&b.left, if compound { Access::Write } else { Access::Read });
                match b.op {
                    Add(_) | Sub(_) | Mul(_) | Div(_) | Rem(_) if !compound => left,
                    _ => Ty::Unknown,
                }
            }
            Expr::Unary(u) => match u.op {
                syn::UnOp::Deref(_) => {
                    let t = self.expr(&u.expr, acc);
                    match t {
                        Ty::Std(Std::Ptr, _) | Ty::Guard(_) => deref(&t),
                        other => other,
                    }
                }
                _ => self.expr(&u.expr, Access::Read),
            },
            Expr::Reference(r) => {
                let inner = if r.mutability.is_some() { Access::Mutate } else { Access::Read };
                self.expr(&r.expr, inner)
            }
            Expr::RawAddr(r) => self.expr(&r.expr, Access::Read),
            Expr::Index(i) => {
                let base_acc =
                    if matches!(acc, Access::Write | Access::Mutate) { Access::Mutate } else { Access::Read };
                let base = self.expr(&i.expr, base_acc);
                self.expr(&i.index, Access::Read);
                match deref(&base) {
                    Ty::Std(Std::Seq, args) => args.first().cloned().unwrap_or(Ty::Unknown),
                    Ty::Std(Std::Map, args) => args.get(1).cloned().unwrap_or(Ty::Unknown),
                    _ => Ty::Unknown,
                }
            }
            Expr::Try(t) => {
                let inner = self.expr(&t.expr, acc);
                match &inner {
                    Ty::Std(Std::Option, args) | Ty::Std(Std::Result, args) => {
                        args.first().cloned().unwrap_or(Ty::Unknown)
                    }
                    Ty::Guard(_) => inner,
                    _ => Ty::Unknown,
                }
            }
            Expr::Await(a) => self.expr(&a.base, acc),
            Expr::Paren(p) => self.expr(&p.expr, acc),
            Expr::Group(g) => self.expr(&g.expr, acc),
            Expr::Cast(c) => {
                self.expr(&c.expr, Access::Read);
                self.lower(&c.ty, true)
            }
            Expr::Block(b) => self.block(&b.block),
            Expr::Unsafe(u) => self.block(&u.block),
            Expr::Async(a) => {
                let saved = self.hint.take();
                let t = self.block(&a.block);
                self.hint = saved;
                t
            }
            Expr::TryBlock(t) => self.block(&t.block),
            Expr::Const(c) => self.block(&c.block),
            Expr::If(i) => {
                self.push();
                self.expr(&i.cond, Access::Read);
                let t = self.block(&i.then_branch);
                self.pop();
                let other = i.else_branch.as_ref().map(|(_, e)| self.expr(e, Access::Read));
                if t.is_unknown() {
                    other.unwrap_or(Ty::Unknown)
                } else {
                    t
                }
            }
            Expr::Let(l) => {
                let t = self.expr(&l.expr, Access::Read);
                self.pat(&l.pat, &t, false);
                Ty::Unknown
            }
            Expr::Match(m) => {
                let t = self.expr(&m.expr, Access::Read);
                let mut result = Ty::Unknown;
                for arm in &m.arms {
                    self.push();
                    self.pat(&arm.pat, &t, false);
                    if let Some((_, g)) = &arm.guard {
                        self.expr(g, Access::Read);
                    }
                    let r = self.expr(&arm.body, Access::Read);
                    if result.is_unknown() {
                        result = r;
                    }
                    self.pop();
                }
                result
            }
            Expr::While(w) => {
                self.push();
                self.expr(&w.cond, Access::Read);
                self.block(&w.body);
                self.pop();
                Ty::Unknown
            }
            Expr::Loop(l) => {
                self.block(&l.body);
                Ty::Unknown
            }
            Expr::ForLoop(f) => {
                let t = self.expr(&f.expr, Access::Read);
                self.push();
                self.pat(&f.pat, &element(&t), false);
                self.block(&f.body);
                self.pop();
                Ty::Unknown
            }
            Expr::Closure(c) => {
                let hint = self.hint.take();
                self.scopes.push(HashMap::new());
                let mut params = vec![];
                for (i, input) in c.inputs.iter().enumerate() {
                    let given = hint.as_ref().and_then(|h| h.get(i).cloned()).unwrap_or(Ty::Unknown);
                    let ty = match input {
                        Pat::Type(pt) => {
                            let t = self.lower(&pt.ty, true);
                            self.pat(&pt.pat, &t, false);
                            t
                        }
                        p => {
                            self.pat(p, &given, false);
                            given
                        }
                    };
                    params.push(ty);
                }
                if let ReturnType::Type(_, t) = &c.output {
                    self.lower(t, true);
                }
                let body = self.expr(&c.body, Access::Read);
                self.scopes.pop();
                Ty::Fn(params, Box::new(body))
            }
            Expr::Struct(s) => self.struct_lit(s),
            Expr::Tuple(t) => Ty::Tuple(t.elems.iter().map(|e| self.expr(e, Access::Read)).collect()),
            Expr::Array(a) => {
                let mut first = Ty::Unknown;
                for (i, e) in a.elems.iter().enumerate() {
                    let t = self.expr(e, Access::Read);
                    if i == 0 {
                        first = t;
                    }
                }
                Ty::Std(Std::Seq, vec![first])
            }
            Expr::Repeat(r) => {
                let t = self.expr(&r.expr, Access::Read);
                self.expr(&r.len, Access::Read);
                Ty::Std(Std::Seq, vec![t])
            }
            Expr::Range(r) => {
                if let Some(s) = &r.start {
                    self.expr(s, Access::Read);
                }
                if let Some(e) = &r.end {
                    self.expr(e, Access::Read);
                }
                Ty::Unknown
            }
            Expr::Return(r) => {
                if let Some(e) = &r.expr {
                    self.expr(e, Access::Read);
                }
                Ty::Unknown
            }
            Expr::Break(b) => {
                if let Some(e) = &b.expr {
                    self.expr(e, Access::Read);
                }
                Ty::Unknown
            }
            Expr::Yield(y) => {
                if let Some(e) = &y.expr {
                    self.expr(e, Access::Read);
                }
                Ty::Unknown
            }
            Expr::Macro(m) => self.mac(&m.mac),
            _ => Ty::Unknown,
        }
    }

    /// What a write's place starts from; a read lands on no held value.
    fn write_root(&self, acc: Access, base: &Expr) -> Root {
        if matches!(acc, Access::Write | Access::Mutate) {
            self.root(base)
        } else {
            Root::Elsewhere
        }
    }

    /// What an expression's place starts from: a local the function owns, or a value kept in a field of `self`
    /// (`self.info` in `self.info.width = …`), which is the type's own state rather than another object's; a local
    /// held by value is the function's own copy.
    fn root(&self, e: &Expr) -> Root {
        let mut current = e;
        let mut through_field = false;
        loop {
            current = match current {
                Expr::Field(f) => {
                    through_field = true;
                    &f.base
                }
                Expr::Path(p) if through_field && p.qself.is_none() && p.path.is_ident("self") => return Root::Local,
                Expr::Index(i) => &i.expr,
                Expr::Paren(p) => &p.expr,
                Expr::Group(g) => &g.expr,
                Expr::Unary(u) if matches!(u.op, syn::UnOp::Deref(_)) => &u.expr,
                Expr::MethodCall(m) if types::is_passthrough(&m.method.to_string()) => &m.receiver,
                Expr::Try(t) => &t.expr,
                Expr::Path(p) => {
                    let local = p
                        .qself
                        .is_none()
                        .then(|| p.path.get_ident())
                        .flatten()
                        .and_then(|i| self.local(&i.to_string()));
                    return match local {
                        Some(l) if l.value => Root::Owned,
                        Some(l) if l.owned => Root::Local,
                        _ => Root::Elsewhere,
                    };
                }
                _ => return Root::Elsewhere,
            };
        }
    }

    fn path_expr(&mut self, p: &'static syn::ExprPath, acc: Access) -> Ty {
        let path = &p.path;
        if let Some(q) = &p.qself {
            // `<T as Trait>::item`: the trait's item.
            self.lower(&q.ty, true);
            let segs = segments(path);
            if q.position > 0 && segs.len() > q.position {
                let trait_segs = &segs[..q.position];
                let name = &segs[segs.len() - 1];
                let traits = self.resolve_segs(trait_segs, path.leading_colon.is_some(), Ns::Type);
                let at = self.at(path.segments.last().unwrap().ident.span());
                for t in traits {
                    if let Some(d) = self.w.assoc(t, name).into_iter().next() {
                        self.rec(
                            d,
                            at,
                            if acc == Access::Call { Access::Call } else { Access::Read },
                            false,
                            acc != Access::Call,
                            'p',
                        );
                        return Ty::FnDef(d, None);
                    }
                }
            }
            return Ty::Unknown;
        }
        if let Some(ident) = path.get_ident() {
            let name = ident.to_string();
            if let Some(l) = self.local(&name) {
                return l.ty.clone();
            }
        }
        let segs = segments(path);
        for seg in &path.segments {
            self.generic_args(&seg.arguments, true);
        }
        self.prefix_refs(path, Access::Read);
        let last = path.segments.last().unwrap();
        let at = self.at(last.ident.span());
        // The whole path as a value.
        if !(segs.len() >= 2 && (segs[0] == "Self" || self.generic(&segs[0]).is_some())) {
            let defs = self.resolve_segs(&segs, path.leading_colon.is_some(), Ns::Value);
            if !defs.is_empty() {
                return self.value_defs(&defs, at, acc);
            }
            // A macro takes a type where an expression could stand: `register!(Settings)`.
            let types = self.resolve_segs(&segs, path.leading_colon.is_some(), Ns::Type);
            if !types.is_empty() {
                self.value_defs(&types, at, Access::Read);
                return Ty::Unknown;
            }
        }
        if segs.len() == 1 && segs[0] == "Self" {
            if let Some(d) = self.self_def {
                self.rec(d, at, if acc == Access::Call { Access::Call } else { Access::Read }, false, false, 'p');
                return if acc == Access::Call { Ty::FnDef(d, None) } else { Ty::Adt(d, vec![]) };
            }
            return Ty::Unknown;
        }
        if segs.len() < 2 {
            return Ty::Unknown;
        }
        // `Type::item`: an associated function or constant, or a variant of an enum behind an alias or `Self`.
        let type_segs = &segs[..segs.len() - 1];
        let name = &segs[segs.len() - 1];
        let owner: Ty = if type_segs.len() == 1 && type_segs[0] == "Self" {
            self.self_ty.clone().unwrap_or(Ty::Unknown)
        } else if type_segs.len() == 1 && self.generic(&type_segs[0]).is_some() {
            self.generic(&type_segs[0]).unwrap()
        } else {
            let defs = self.resolve_segs(type_segs, path.leading_colon.is_some(), Ns::Type);
            let type_seg = &path.segments[path.segments.len() - 2];
            let type_at = self.at(type_seg.ident.span());
            let args = match &type_seg.arguments {
                syn::PathArguments::AngleBracketed(_) => self.generic_args(&type_seg.arguments, false),
                _ => vec![],
            };
            match defs.first() {
                Some(d) => {
                    for d in &defs {
                        self.rec(*d, type_at, Access::Read, false, false, 'p');
                    }
                    self.adt(*d, args)
                }
                None => match std_kind(&type_segs[type_segs.len() - 1]) {
                    Some(k) => Ty::Std(k, args),
                    None => Ty::Unknown,
                },
            }
        };
        if let Ty::Adt(def, _) = &owner {
            if let Some(info) = self.w.type_info(*def) {
                let variants: Vec<DefId> =
                    info.variants.iter().copied().filter(|v| self.w.def(*v).name == *name).collect();
                if !variants.is_empty() {
                    return self.value_defs(&variants, at, acc);
                }
            }
        }
        let members = self.members_of(&owner, name);
        if members.is_empty() {
            return Ty::Unknown;
        }
        for d in &members {
            let kind = self.w.def(*d).kind;
            let (access, handed) = match kind {
                Kind::Method if acc == Access::Call => (Access::Call, false),
                Kind::Method => (Access::Read, true),
                _ => (Access::Read, false),
            };
            self.rec(*d, at, access, false, handed, 'p');
        }
        let first = members[0];
        match self.w.def(first).kind {
            Kind::Method => Ty::FnDef(first, Some(Box::new(owner))),
            _ => self.value_type(first),
        }
    }

    fn value_defs(&mut self, defs: &[DefId], at: usize, acc: Access) -> Ty {
        let mut ty = Ty::Unknown;
        for (i, d) in defs.iter().enumerate() {
            let kind = self.w.def(*d).kind;
            let (access, handed) = match kind {
                Kind::Fn | Kind::Method if acc == Access::Call => (Access::Call, false),
                Kind::Fn | Kind::Method => (Access::Read, true),
                Kind::Struct | Kind::Variant if acc == Access::Call => (Access::Call, false),
                Kind::Static | Kind::Const if matches!(acc, Access::Write | Access::Mutate) => (acc, false),
                _ => (Access::Read, false),
            };
            self.rec(*d, at, access, false, handed, 'p');
            if i == 0 {
                ty = match kind {
                    Kind::Fn | Kind::Method => Ty::FnDef(*d, None),
                    Kind::Struct | Kind::Variant if acc == Access::Call => Ty::FnDef(*d, None),
                    Kind::Struct => Ty::Adt(*d, vec![]),
                    Kind::Variant => self.w.def(*d).parent.map(|p| Ty::Adt(p, vec![])).unwrap_or(Ty::Unknown),
                    Kind::Const | Kind::Static | Kind::AssocConst => self.value_type(*d),
                    _ => Ty::Unknown,
                };
            }
        }
        ty
    }

    fn call(&mut self, c: &'static syn::ExprCall) -> Ty {
        if let Expr::Path(p) = &*c.func {
            if p.qself.is_none() {
                if let Some(t) = self.std_ctor(&p.path, c) {
                    return t;
                }
            }
        }
        let callee = self.expr(&c.func, Access::Call);
        let params = match &callee {
            Ty::FnDef(d, recv) => self.param_types(*d, recv.as_deref()),
            Ty::Fn(params, _) => params.clone(),
            _ => vec![],
        };
        for (i, a) in c.args.iter().enumerate() {
            if matches!(a, Expr::Closure(_)) {
                if let Some(Ty::Fn(ps, _)) = params.get(i) {
                    self.hint = Some(ps.clone());
                }
            }
            self.expr(a, Access::Read);
            self.hint = None;
        }
        match callee {
            Ty::FnDef(d, recv) => self.call_result(d, recv.as_deref()),
            Ty::Fn(_, ret) => *ret,
            _ => Ty::Unknown,
        }
    }

    /// `Some(x)`, `Ok(x)`, `Arc::new(x)`, `Vec::new()`: std constructors give std types around the argument.
    fn std_ctor(&mut self, path: &syn::Path, c: &'static syn::ExprCall) -> Option<Ty> {
        let segs = segments(path);
        let n = segs.len();
        let local = !self.resolve_segs(&segs, path.leading_colon.is_some(), Ns::Value).is_empty();
        if local {
            return None;
        }
        let kind: Option<(Std, usize)> = match (n, segs.last().map(String::as_str)) {
            (1, Some("Some")) => Some((Std::Option, 0)),
            (1, Some("Ok")) => Some((Std::Result, 0)),
            (1, Some("Err")) => Some((Std::Result, 1)),
            (_, Some(m)) if n >= 2 => {
                let ty_name = &segs[n - 2];
                let resolved = !self.resolve_segs(&segs[..n - 1], path.leading_colon.is_some(), Ns::Type).is_empty();
                match std_kind(ty_name) {
                    Some(k) if !resolved && matches!(m, "new" | "from" | "pin" | "new_cyclic") => Some((k, 0)),
                    Some(k) if !resolved && matches!(m, "default" | "with_capacity" | "new_in") => {
                        Some((k, usize::MAX))
                    }
                    _ => None,
                }
            }
            _ => None,
        };
        let (kind, slot) = kind?;
        let mut arg = Ty::Unknown;
        for (i, a) in c.args.iter().enumerate() {
            let t = self.expr(a, Access::Read);
            if i == 0 {
                arg = t;
            }
        }
        if slot == usize::MAX {
            return Some(Ty::Std(kind, vec![]));
        }
        let mut args = vec![Ty::Unknown; slot + 1];
        args[slot] = arg;
        Some(Ty::Std(kind, args))
    }

    fn method_call(&mut self, m: &'static syn::ExprMethodCall, acc: Access) -> Ty {
        let name = m.method.to_string();
        let recv_acc = if types::is_mutator(&name)
            || (types::is_passthrough(&name) && matches!(acc, Access::Mutate | Access::Write))
        {
            Access::Mutate
        } else {
            Access::Read
        };
        let recv = self.expr(&m.receiver, recv_acc);
        if let Some(turbofish) = &m.turbofish {
            for g in &turbofish.args {
                if let syn::GenericArgument::Type(t) = g {
                    self.lower(t, true);
                }
            }
        }
        let at = self.at(m.method.span());
        let targets: Vec<DefId> =
            self.members_of(&recv, &name).into_iter().filter(|d| self.w.def(*d).kind == Kind::Method).collect();
        if !targets.is_empty() {
            self.out.resolved_members += 1;
            for t in &targets {
                self.rec(*t, at, Access::Call, false, false, 'm');
            }
            let params = self.param_types(targets[0], Some(&recv));
            for (i, a) in m.args.iter().enumerate() {
                if matches!(a, Expr::Closure(_)) {
                    if let Some(Ty::Fn(ps, _)) = params.get(i) {
                        self.hint = Some(ps.clone());
                    }
                }
                self.expr(a, Access::Read);
                self.hint = None;
            }
            return self.call_result(targets[0], Some(&recv));
        }
        if deref(&recv).is_unknown() {
            self.out.unknown_receivers += 1;
        }
        let hint = closure_params(&recv, &name);
        let mut closure_ret = None;
        for a in &m.args {
            if matches!(a, Expr::Closure(_)) && hint.is_some() {
                self.hint = hint.clone();
            }
            let t = self.expr(a, Access::Read);
            self.hint = None;
            if let (Expr::Closure(_), Ty::Fn(_, r)) = (a, &t) {
                closure_ret = Some((**r).clone());
            }
        }
        std_method(&recv, &name, closure_ret.as_ref())
    }

    fn struct_lit(&mut self, s: &'static syn::ExprStruct) -> Ty {
        let segs = segments(&s.path);
        let last = s.path.segments.last().unwrap();
        let at = self.at(last.ident.span());
        let mut target: Option<DefId> = None;
        let mut ty = Ty::Unknown;
        if segs.len() == 1 && segs[0] == "Self" {
            if let Some(d) = self.self_def {
                target = Some(d);
                ty = self.self_ty.clone().unwrap_or(Ty::Adt(d, vec![]));
            }
        } else if segs.len() == 2 && segs[0] == "Self" {
            if let Some(d) = self.self_def {
                if let Some(info) = self.w.type_info(d) {
                    target = info.variants.iter().copied().find(|v| self.w.def(*v).name == segs[1]);
                    ty = Ty::Adt(d, vec![]);
                }
            }
        } else {
            for seg in &s.path.segments {
                self.generic_args(&seg.arguments, true);
            }
            self.prefix_refs(&s.path, Access::Read);
            let defs = self.resolve(&s.path, Ns::Type);
            if let Some(d) = defs.first() {
                let resolved = match self.w.def(*d).kind {
                    Kind::Alias => match self.adt(*d, vec![]) {
                        Ty::Adt(real, _) => Some(real),
                        _ => None,
                    },
                    _ => Some(*d),
                };
                if self.w.def(*d).kind == Kind::Alias {
                    self.rec(*d, at, Access::Call, false, false, 'p');
                }
                target = resolved;
                ty = match resolved.map(|r| (r, self.w.def(r).kind)) {
                    Some((r, Kind::Variant)) => self.w.def(r).parent.map(|p| Ty::Adt(p, vec![])).unwrap_or(Ty::Unknown),
                    Some((r, _)) => Ty::Adt(r, vec![]),
                    None => Ty::Unknown,
                };
            }
        }
        if let Some(t) = target {
            if self.w.def(t).kind != Kind::Alias {
                self.rec(t, at, Access::Call, false, false, 'p');
            }
        }
        for fv in &s.fields {
            if let Member::Named(ident) = &fv.member {
                if let Some(t) = target {
                    if matches!(self.w.def(t).kind, Kind::Struct | Kind::Union) {
                        if let Some(info) = self.w.type_info(t) {
                            if let Some(f) = info.fields.iter().copied().find(|f| *ident == self.w.def(*f).name) {
                                // Filling in a value as it is built: an oracle pair, not a reference of the model.
                                let fat = self.at(ident.span());
                                self.out.pairs.push(Pair { file: self.file, at: fat, target: f, kind: 'l' });
                            }
                        }
                    }
                }
            }
            self.expr(&fv.expr, Access::Read);
        }
        if let Some(rest) = &s.rest {
            self.expr(rest, Access::Read);
        }
        ty
    }

    // ---- patterns ----

    fn pat(&mut self, p: &'static Pat, ty: &Ty, owned: bool) {
        match p {
            Pat::Ident(pi) => {
                if let Some((_, sub)) = &pi.subpat {
                    self.pat(sub, ty, false);
                }
                let name = pi.ident.to_string();
                if pi.by_ref.is_none()
                    && pi.mutability.is_none()
                    && pi.subpat.is_none()
                    && name.starts_with(|c: char| c.is_uppercase())
                {
                    let defs: Vec<DefId> = self
                        .resolve_segs(std::slice::from_ref(&name), false, Ns::Value)
                        .into_iter()
                        .filter(|d| {
                            matches!(self.w.def(*d).kind, Kind::Variant | Kind::Const | Kind::Static | Kind::Struct)
                        })
                        .collect();
                    if !defs.is_empty() {
                        let at = self.at(pi.ident.span());
                        for d in defs {
                            self.rec(d, at, Access::Read, false, false, 'p');
                        }
                        return;
                    }
                }
                self.bind_local(&name, ty.clone(), owned && pi.by_ref.is_none());
            }
            Pat::Type(pt) => {
                let t = self.lower(&pt.ty, true);
                self.pat(&pt.pat, &t, owned);
            }
            Pat::Reference(r) => self.pat(&r.pat, &deref(ty), false),
            Pat::Paren(pp) => self.pat(&pp.pat, ty, owned),
            Pat::Tuple(t) => {
                let elems = match deref(ty) {
                    Ty::Tuple(e) => e,
                    _ => vec![],
                };
                for (i, e) in t.elems.iter().enumerate() {
                    self.pat(e, &elems.get(i).cloned().unwrap_or(Ty::Unknown), false);
                }
            }
            Pat::TupleStruct(ts) => {
                let segs = segments(&ts.path);
                let name = segs.last().cloned().unwrap_or_default();
                let base = deref(ty);
                self.prefix_refs(&ts.path, Access::Read);
                let local_defs = self.pattern_defs(&ts.path);
                if local_defs.is_empty() {
                    let inner = match (name.as_str(), &base) {
                        ("Some", Ty::Std(Std::Option, a)) | ("Ok", Ty::Std(Std::Result, a)) => {
                            a.first().cloned().unwrap_or(Ty::Unknown)
                        }
                        ("Err", Ty::Std(Std::Result, a)) => a.get(1).cloned().unwrap_or(Ty::Unknown),
                        _ => Ty::Unknown,
                    };
                    for e in &ts.elems {
                        self.pat(e, &inner, false);
                    }
                    return;
                }
                let at = self.at(ts.path.segments.last().unwrap().ident.span());
                for d in &local_defs {
                    self.rec(*d, at, Access::Read, false, false, 'p');
                }
                let field_types = self.positional_types(local_defs[0], &base);
                for (i, e) in ts.elems.iter().enumerate() {
                    self.pat(e, &field_types.get(i).cloned().unwrap_or(Ty::Unknown), false);
                }
            }
            Pat::Struct(ps) => {
                self.prefix_refs(&ps.path, Access::Read);
                let defs = self.pattern_defs(&ps.path);
                let base = deref(ty);
                if let Some(seg) = ps.path.segments.last() {
                    let at = self.at(seg.ident.span());
                    for d in &defs {
                        self.rec(*d, at, Access::Read, false, false, 'p');
                    }
                }
                let def = defs.first().copied();
                for fp in &ps.fields {
                    let fty = match (&fp.member, def) {
                        (Member::Named(ident), Some(d)) => {
                            let name = ident.to_string();
                            match self.w.def(d).kind {
                                Kind::Struct | Kind::Union => {
                                    let recv = match &base {
                                        Ty::Adt(b, _) if *b == d => base.clone(),
                                        _ => Ty::Adt(d, vec![]),
                                    };
                                    match self.field_of(&recv, &name) {
                                        Some((field, t)) => {
                                            let at = self.at(ident.span());
                                            self.rec(field, at, Access::Read, false, false, 'f');
                                            t
                                        }
                                        None => Ty::Unknown,
                                    }
                                }
                                Kind::Variant => self.variant_field(d, &base, &name),
                                _ => Ty::Unknown,
                            }
                        }
                        _ => Ty::Unknown,
                    };
                    self.pat(&fp.pat, &fty, false);
                }
            }
            Pat::Or(o) => {
                for case in &o.cases {
                    self.pat(case, ty, false);
                }
            }
            Pat::Slice(s) => {
                let el = element(ty);
                for e in &s.elems {
                    self.pat(e, &el, false);
                }
            }
            Pat::Path(pp) => {
                self.prefix_refs(&pp.path, Access::Read);
                let defs = self.pattern_defs(&pp.path);
                if let Some(seg) = pp.path.segments.last() {
                    let at = self.at(seg.ident.span());
                    for d in defs {
                        self.rec(d, at, Access::Read, false, false, 'p');
                    }
                }
            }
            _ => {}
        }
    }

    /// The struct or variant a pattern's path names, `Self::Variant` included.
    fn pattern_defs(&self, path: &syn::Path) -> Vec<DefId> {
        let segs = segments(path);
        if segs.first().map(|s| s == "Self").unwrap_or(false) {
            let Some(d) = self.self_def else { return vec![] };
            if segs.len() == 1 {
                return vec![d];
            }
            return self
                .w
                .type_info(d)
                .map(|info| info.variants.iter().copied().filter(|v| self.w.def(*v).name == segs[1]).collect())
                .unwrap_or_default();
        }
        let mut defs = self.resolve_segs(&segs, path.leading_colon.is_some(), Ns::Value);
        if defs.is_empty() {
            defs = self.resolve_segs(&segs, path.leading_colon.is_some(), Ns::Type);
        }
        if defs.is_empty() && segs.len() >= 2 {
            // A variant through an alias of its enum.
            let owners = self.resolve_segs(&segs[..segs.len() - 1], path.leading_colon.is_some(), Ns::Type);
            for o in owners {
                let real = match self.w.def(o).kind {
                    Kind::Alias => match lower_alias_def(self.w, o) {
                        Ty::Adt(r, _) => r,
                        _ => continue,
                    },
                    _ => o,
                };
                if let Some(info) = self.w.type_info(real) {
                    defs.extend(info.variants.iter().copied().filter(|v| self.w.def(*v).name == segs[segs.len() - 1]));
                }
            }
        }
        defs.into_iter()
            .filter(|d| {
                matches!(self.w.def(*d).kind, Kind::Struct | Kind::Variant | Kind::Union | Kind::Const | Kind::Static)
            })
            .collect()
    }

    fn enum_subst(&self, variant: DefId, base: &Ty) -> HashMap<String, Ty> {
        let Some(parent) = self.w.def(variant).parent else { return HashMap::new() };
        let args = match base {
            Ty::Adt(b, args) if *b == parent => args.clone(),
            _ => vec![],
        };
        self.type_generics(parent).map(|g| self.subst_of(g, &args)).unwrap_or_default()
    }

    fn positional_types(&self, def: DefId, base: &Ty) -> Vec<Ty> {
        let d = self.w.def(def);
        match (d.kind, d.src) {
            (Kind::Variant, Src::Variant(v)) => {
                let subst = self.enum_subst(def, base);
                v.fields
                    .iter()
                    .map(|f| lower_in(self.w, &Env { module: d.module, subst: &subst, self_ty: None }, &f.ty, 0))
                    .collect()
            }
            (Kind::Struct, _) => {
                let recv = match base {
                    Ty::Adt(b, _) if *b == def => base.clone(),
                    _ => Ty::Adt(def, vec![]),
                };
                let count = self.w.type_info(def).map(|i| i.fields.len()).unwrap_or(0);
                (0..count)
                    .map(|i| self.field_of(&recv, &i.to_string()).map(|(_, t)| t).unwrap_or(Ty::Unknown))
                    .collect()
            }
            _ => vec![],
        }
    }

    fn variant_field(&self, variant: DefId, base: &Ty, name: &str) -> Ty {
        let d = self.w.def(variant);
        let Src::Variant(v) = d.src else { return Ty::Unknown };
        let subst = self.enum_subst(variant, base);
        v.fields
            .iter()
            .find(|f| f.ident.as_ref().map(|i| i == name).unwrap_or(false))
            .map(|f| lower_in(self.w, &Env { module: d.module, subst: &subst, self_ty: None }, &f.ty, 0))
            .unwrap_or(Ty::Unknown)
    }

    // ---- macros ----

    /// Macro arguments are read as expressions when they parse as such: `format!`, `vec!`, `assert!`, logging
    /// macros with `name = %value` fields. A format string is read for the names in its braces, and an argument that
    /// is no expression for the names in it. Macros are not expanded.
    fn mac(&mut self, mac: &'static syn::Macro) -> Ty {
        let name = crate::tree::last_ident(&mac.path);
        if name == "matches" {
            if let Ok((e, p, guard)) = mac.parse_body_with(|input: ParseStream| {
                let e: Expr = input.parse()?;
                input.parse::<Token![,]>()?;
                let p = Pat::parse_multi_with_leading_vert(input)?;
                let guard = if input.parse::<Option<Token![if]>>()?.is_some() { Some(input.parse()?) } else { None };
                let _: TokenStream = input.parse()?;
                Ok((leaked(e), &*Box::leak(Box::new(p)), guard.map(leaked)))
            }) {
                let t = self.expr(e, Access::Read);
                self.push();
                self.pat(p, &t, false);
                if let Some(guard) = guard {
                    self.expr(guard, Access::Read);
                }
                self.pop();
            }
            return Ty::Unknown;
        }
        let args = macro_args(mac.tokens.clone());
        let formats = self.w.formats(&name);
        let mut first = None;
        for arg in &args {
            // `format!("{x}", x = 1)` names the argument itself.
            if let (Some(field), false) = (&arg.name, formats) {
                self.constant(&field.to_string(), self.at(field.span()));
            }
            match &arg.value {
                Value::Expr(e) => {
                    let written = first.is_none() && matches!(name.as_str(), "write" | "writeln");
                    let t = self.expr(e, if written { Access::Mutate } else { Access::Read });
                    first.get_or_insert(t);
                }
                Value::Grammar(tokens) => self.grammar(tokens.clone()),
            }
        }
        if formats {
            self.captured(&name, &args);
        }
        match name.as_str() {
            "vec" => Ty::Std(Std::Seq, vec![first.unwrap_or(Ty::Unknown)]),
            _ => Ty::Unknown,
        }
    }

    /// Tokens of a macro's own grammar (`{ "key": NAME }` of `json!`, the arms of `select!`): every expression that
    /// starts among them is read; the other tokens are the grammar's words and signs.
    fn grammar(&mut self, tokens: TokenStream) {
        self.push();
        for part in grammar_parts(tokens) {
            match part {
                Part::Expr(e) => {
                    self.expr(e, Access::Read);
                }
                Part::Field(name) => self.constant(&name.to_string(), self.at(name.span())),
                Part::Group(tokens) => self.grammar(tokens),
            }
        }
        self.pop();
    }

    /// A name that stands where only a constant or a type of the code around can be meant — in the braces of a format
    /// string, before the colon or the equals sign of a macro's field — is read when it is one: `count` of
    /// `{ count: 1 }` is the field's own name, whatever function has it too.
    fn constant(&mut self, name: &str, at: usize) {
        if self.local(name).is_some() {
            return;
        }
        let name = [name.to_string()];
        let mut defs = self.resolve_segs(&name, false, Ns::Value);
        if defs.is_empty() {
            defs = self.resolve_segs(&name, false, Ns::Type);
        }
        defs.retain(|d| self.w.def(*d).kind != Kind::Fn);
        self.value_defs(&defs, at, Access::Read);
    }

    /// The constants a format string takes from the code around it are read: `"{NAME}"`, `"{x:>WIDTH$}"`.
    fn captured(&mut self, name: &str, args: &[Argument]) {
        // The values `assert_eq!` compares come before its text, and either may be a string itself.
        let compared = match name {
            "assert_eq" | "assert_ne" | "debug_assert_eq" | "debug_assert_ne" => 2,
            _ => 0,
        };
        let format = args.iter().enumerate().skip(compared).find_map(|(i, arg)| match arg {
            Argument {
                name: None,
                named: false,
                value: Value::Expr(Expr::Lit(syn::ExprLit { lit: syn::Lit::Str(text), .. })),
            } => Some((text, &args[i + 1..])),
            _ => None,
        });
        let Some((text, given)) = format else { return };
        let start = self.at(text.span());
        for (offset, name) in captures(&text.token().to_string()) {
            // `format!("{NAME}", NAME = value)`: the argument of that name.
            if !given.iter().any(|arg| arg.name.as_ref().is_some_and(|given| *given == name)) {
                self.constant(&name, start + offset);
            }
        }
    }
}

fn leaked(e: Expr) -> &'static Expr {
    Box::leak(Box::new(e))
}

/// The names in the braces of a format string that stand for variables — `{name}`, `{name:?}`, and the width and the
/// precision of `{x:>width$.places$}` — each with its byte offset in the literal as written, quotes included. `{{` is
/// a brace of the text, and a number is a positional argument.
fn captures(literal: &str) -> Vec<(usize, String)> {
    let raw = literal.starts_with('r');
    let bytes = literal.as_bytes();
    let mut found = vec![];
    let mut add = |at: usize, text: &str| {
        // `{:0width$}`: the zero is a flag.
        let name = text.trim_start_matches(|c: char| c.is_ascii_digit() || c.is_whitespace());
        if !name.is_empty() && name.trim_end().chars().all(|c| c.is_alphanumeric() || c == '_') {
            found.push((at + text.len() - name.len(), name.trim_end().to_string()));
        }
    };
    let mut at = 0;
    while at < bytes.len() {
        match bytes[at] {
            // `\u{2014}` has braces of its own.
            b'\\' if !raw && bytes.get(at + 1) == Some(&b'u') => at += literal[at..].find('}').unwrap_or(0),
            b'\\' if !raw => at += 1,
            b'{' if bytes.get(at + 1) == Some(&b'{') => at += 1,
            b'{' => {
                let start = at + 1;
                let Some(length) = literal[start..].find('}') else { break };
                let argument = &literal[start..start + length];
                let (name, spec) = argument.split_once(':').unwrap_or((argument, ""));
                add(start, name);
                let spec_at = start + length - spec.len();
                for (end, _) in spec.match_indices('$') {
                    let from = spec[..end]
                        .char_indices()
                        .rev()
                        .take_while(|(_, c)| c.is_alphanumeric() || *c == '_')
                        .last()
                        .map_or(end, |(i, _)| i);
                    add(spec_at + from, &spec[from..end]);
                }
                at = start + length;
            }
            _ => {}
        }
        at += 1;
    }
    found
}

/// An argument of a macro call.
struct Argument {
    /// The name in `name = value` and `name: value`.
    name: Option<Ident>,
    /// Something stands before the value: a name, a path of fields (`user.id = 1`), a string.
    named: bool,
    value: Value,
}

enum Value {
    Expr(&'static Expr),
    /// It does not parse as an expression.
    Grammar(TokenStream),
}

/// The arguments of a macro call: split at top-level commas (and `;` of `vec![x; n]`), with the `%`/`?` sigils and
/// `name =` / `name:` prefixes of logging macros taken off.
fn macro_args(tokens: TokenStream) -> Vec<Argument> {
    use proc_macro2::Spacing;
    let mut pieces: Vec<Vec<TokenTree>> = vec![vec![]];
    for t in tokens {
        match &t {
            TokenTree::Punct(p) if matches!(p.as_char(), ',' | ';') && p.spacing() == Spacing::Alone => {
                pieces.push(vec![]);
            }
            _ => pieces.last_mut().unwrap().push(t),
        }
    }
    let mut out = vec![];
    for mut piece in pieces.into_iter().filter(|piece| !piece.is_empty()) {
        let mut prefix = vec![];
        // `name: value` (tracing's target:, parent:).
        if piece.len() > 2 {
            if let (TokenTree::Ident(_), TokenTree::Punct(p)) = (&piece[0], &piece[1]) {
                if p.as_char() == ':' && p.spacing() == Spacing::Alone {
                    prefix = piece.drain(..2).collect();
                }
            }
        }
        // `field = value`, `field.path = %value`.
        let eq = piece
            .iter()
            .position(|t| matches!(t, TokenTree::Punct(p) if p.as_char() == '=' && p.spacing() == Spacing::Alone));
        if let Some(eq) = eq {
            let lhs_plain = piece[..eq].iter().all(|t| match t {
                TokenTree::Ident(_) => true,
                TokenTree::Punct(p) => p.as_char() == '.',
                TokenTree::Literal(_) => true,
                _ => false,
            });
            let prev_is_op = eq > 0
                && matches!(&piece[eq - 1], TokenTree::Punct(p) if matches!(p.as_char(), '=' | '!' | '<' | '>' | '+' | '-' | '*' | '/' | '%' | '&' | '|' | '^'));
            if lhs_plain && !prev_is_op {
                prefix = piece.drain(..=eq).collect();
            }
        }
        while let Some(TokenTree::Punct(p)) = piece.first() {
            if p.as_char() == '%' || p.as_char() == '?' {
                piece.remove(0);
            } else {
                break;
            }
        }
        let name = match prefix.as_slice() {
            [TokenTree::Ident(name), TokenTree::Punct(_)] => Some(name.clone()),
            _ => None,
        };
        let value: TokenStream = piece.into_iter().collect();
        let value = match syn::parse2::<Expr>(value.clone()) {
            Ok(e) => Value::Expr(leaked(e)),
            Err(_) => Value::Grammar(value),
        };
        out.push(Argument { name, named: !prefix.is_empty(), value });
    }
    out
}

/// A part of a macro body of its own grammar.
enum Part {
    Expr(&'static Expr),
    /// `name` of `name: value` and `name = value`.
    Field(Ident),
    Group(TokenStream),
}

/// The parts of a macro body of its own grammar that name something: an expression wherever one starts, a path that is
/// no part of one, a field's name, and a group to read in turn.
fn grammar_parts(tokens: TokenStream) -> Vec<Part> {
    let mut parts = vec![];
    let read = |input: ParseStream| {
        while !input.is_empty() {
            let named = input.peek(Ident::peek_any);
            // A member, a class, a lifetime: `.name`, `'name`.
            if input.peek(Token![.]) && !input.peek(Token![..]) && input.peek2(Ident::peek_any) {
                input.parse::<Token![.]>()?;
                input.call(Ident::parse_any)?;
            } else if input.peek(syn::Lifetime) {
                input.parse::<syn::Lifetime>()?;
            } else if named
                && (input.peek2(Token![:]) && !input.peek2(Token![::])
                    || input.peek2(Token![=]) && !input.peek2(Token![==]) && !input.peek2(Token![=>]))
            {
                parts.push(Part::Field(input.call(Ident::parse_any)?));
                input.parse::<TokenTree>()?;
            } else if let Some(e) = next_expr(input)? {
                parts.push(Part::Expr(leaked(e)));
            } else if named {
                parts.push(Part::Expr(leaked(plain_path(input)?)));
            } else if let TokenTree::Group(group) = input.parse::<TokenTree>()? {
                parts.push(Part::Group(group.stream()));
            }
        }
        Ok(())
    };
    // Every branch takes a token, so all of them are read.
    let _ = read.parse2(tokens);
    parts
}

/// The expression that starts here, if one does.
fn next_expr(input: ParseStream) -> syn::Result<Option<Expr>> {
    let ahead = input.fork();
    if ahead.parse::<Expr>().is_err() {
        return Ok(None);
    }
    // Read again by itself: within a stream, `rows[a => b]` passes for the index `rows[a]`.
    let taken = input.fork();
    let mut tokens = TokenStream::new();
    while taken.cursor() != ahead.cursor() {
        tokens.extend([taken.parse::<TokenTree>()?]);
    }
    let whole = syn::parse2(tokens).ok();
    if whole.is_some() {
        input.advance_to(&ahead);
    }
    Ok(whole)
}

/// A path up to its generic arguments: `a::f` of `a::f::<T>`.
fn plain_path(input: ParseStream) -> syn::Result<Expr> {
    let mut path = syn::Path::from(input.call(Ident::parse_any)?);
    while input.peek(Token![::]) && input.peek3(Ident::peek_any) {
        path.segments.push_punct(input.parse()?);
        path.segments.push_value(input.call(Ident::parse_any)?.into());
    }
    Ok(Expr::Path(syn::ExprPath { attrs: vec![], qself: None, path }))
}

/// A `let` that owns its value: built here (a literal, a call, a constructor, a macro), not a place borrowed or
/// moved out of something else.
/// The expression makes a value the binding then holds by value: a struct literal, a call (a constructor's
/// result), a clone.
fn holds_value(e: &Expr) -> bool {
    match e {
        Expr::Struct(_) | Expr::Call(_) => true,
        Expr::Try(t) => holds_value(&t.expr),
        Expr::Await(a) => holds_value(&a.base),
        Expr::Paren(p) => holds_value(&p.expr),
        Expr::MethodCall(m) => match m.method.to_string().as_str() {
            "clone" | "to_owned" | "cloned" => true,
            "unwrap" | "expect" | "unwrap_or_default" | "unwrap_or" | "unwrap_or_else" => holds_value(&m.receiver),
            _ => false,
        },
        _ => false,
    }
}

fn owns(e: &Expr) -> bool {
    match e {
        Expr::Struct(_)
        | Expr::Call(_)
        | Expr::Macro(_)
        | Expr::Lit(_)
        | Expr::Array(_)
        | Expr::Tuple(_)
        | Expr::Closure(_)
        | Expr::Repeat(_)
        | Expr::Range(_)
        | Expr::Async(_)
        | Expr::Binary(_) => true,
        Expr::Try(t) => owns(&t.expr),
        Expr::Await(a) => owns(&a.base),
        Expr::Paren(p) => owns(&p.expr),
        Expr::Block(b) => match b.block.stmts.last() {
            Some(Stmt::Expr(e, None)) => owns(e),
            _ => false,
        },
        Expr::MethodCall(m) => {
            let name = m.method.to_string();
            if borrows(&name) {
                return false;
            }
            if matches!(
                name.as_str(),
                "unwrap"
                    | "expect"
                    | "unwrap_or_default"
                    | "unwrap_or"
                    | "unwrap_or_else"
                    | "ok"
                    | "context"
                    | "with_context"
            ) {
                return owns(&m.receiver);
            }
            true
        }
        _ => false,
    }
}

fn ns_of(kind: Kind, ns: Ns) -> bool {
    match ns {
        Ns::Type => matches!(
            kind,
            Kind::Mod | Kind::Struct | Kind::Enum | Kind::Union | Kind::Trait | Kind::Alias | Kind::Variant
        ),
        Ns::Value => matches!(kind, Kind::Fn | Kind::Const | Kind::Static | Kind::Struct | Kind::Variant),
    }
}

fn merge_bound(a: Ty, b: Ty) -> Ty {
    match (a, b) {
        (Ty::Unknown, b) => b,
        (a, Ty::Unknown) => a,
        (Ty::Dyn(mut x), Ty::Dyn(y)) => {
            for t in y {
                if !x.contains(&t) {
                    x.push(t);
                }
            }
            Ty::Dyn(x)
        }
        (f @ Ty::Fn(..), _) => f,
        (_, f @ Ty::Fn(..)) => f,
        (a, _) => a,
    }
}

fn fn_bound(w: &World, module: ModId, subst: &HashMap<String, Ty>, self_ty: Option<&Ty>, path: &syn::Path) -> Ty {
    let last = path.segments.last().unwrap();
    if !is_fn_trait(&last.ident.to_string()) {
        let segs = segments(path);
        let traits: Vec<DefId> = w
            .resolve_path(module, path.leading_colon.is_some(), &segs, Ns::Type)
            .into_iter()
            .filter(|d| w.def(*d).kind == Kind::Trait)
            .collect();
        return if traits.is_empty() { Ty::Unknown } else { Ty::Dyn(traits) };
    }
    let syn::PathArguments::Parenthesized(args) = &last.arguments else { return Ty::Unknown };
    let env = Env { module, subst, self_ty };
    let params = args.inputs.iter().map(|t| lower_in(w, &env, t, 0)).collect();
    let ret = match &args.output {
        ReturnType::Type(_, t) => lower_in(w, &env, t, 0),
        ReturnType::Default => Ty::Unknown,
    };
    Ty::Fn(params, Box::new(ret))
}

fn lower_alias_def(w: &World, def: DefId) -> Ty {
    let d = w.def(def);
    let Src::Item(Item::Type(alias)) = d.src else { return Ty::Unknown };
    let subst: HashMap<String, Ty> = alias.generics.type_params().map(|p| (p.ident.to_string(), Ty::Unknown)).collect();
    lower_in(w, &Env { module: d.module, subst: &subst, self_ty: None }, &alias.ty, 0)
}

/// Lowers a type declared elsewhere (a field, a return type, an alias), recording nothing.
fn lower_in(w: &World, env: &Env, ty: &syn::Type, depth: usize) -> Ty {
    if depth > 12 {
        return Ty::Unknown;
    }
    let lower = |t: &syn::Type| lower_in(w, env, t, depth + 1);
    match ty {
        syn::Type::Path(tp) => {
            if tp.qself.is_some() {
                return Ty::Unknown;
            }
            let path = &tp.path;
            let last = path.segments.last().unwrap();
            let name = last.ident.to_string();
            if path.segments.len() == 1 {
                if let Some(t) = env.subst.get(&name) {
                    return t.clone();
                }
                if name == "Self" {
                    return env.self_ty.cloned().unwrap_or(Ty::Unknown);
                }
            }
            if path.segments[0].ident == "Self" {
                return Ty::Unknown;
            }
            if is_fn_trait(&name) {
                return fn_bound(w, env.module, env.subst, env.self_ty, path);
            }
            let args: Vec<Ty> = match &last.arguments {
                syn::PathArguments::AngleBracketed(a) => a
                    .args
                    .iter()
                    .filter_map(|g| match g {
                        syn::GenericArgument::Type(t) => Some(lower(t)),
                        _ => None,
                    })
                    .collect(),
                _ => vec![],
            };
            let segs = segments(path);
            let defs = w.resolve_path(env.module, path.leading_colon.is_some(), &segs, Ns::Type);
            if let Some(def) = defs.first() {
                let d = w.def(*def);
                return match d.kind {
                    Kind::Struct | Kind::Enum | Kind::Union => Ty::Adt(*def, args),
                    Kind::Trait => Ty::Dyn(vec![*def]),
                    Kind::Alias => {
                        let Src::Item(Item::Type(alias)) = d.src else { return Ty::Unknown };
                        let subst: HashMap<String, Ty> = alias
                            .generics
                            .type_params()
                            .enumerate()
                            .map(|(i, p)| (p.ident.to_string(), args.get(i).cloned().unwrap_or(Ty::Unknown)))
                            .collect();
                        lower_in(w, &Env { module: d.module, subst: &subst, self_ty: None }, &alias.ty, depth + 1)
                    }
                    _ => Ty::Unknown,
                };
            }
            match std_kind(&name) {
                Some(kind) => Ty::Std(kind, args),
                None => Ty::Unknown,
            }
        }
        syn::Type::Reference(r) => lower(&r.elem),
        syn::Type::Ptr(p) => lower(&p.elem),
        syn::Type::Paren(p) => lower(&p.elem),
        syn::Type::Group(g) => lower(&g.elem),
        syn::Type::Tuple(t) => Ty::Tuple(t.elems.iter().map(lower).collect()),
        syn::Type::Slice(s) => Ty::Std(Std::Seq, vec![lower(&s.elem)]),
        syn::Type::Array(a) => Ty::Std(Std::Seq, vec![lower(&a.elem)]),
        syn::Type::TraitObject(t) => bounds_in(w, env, t.bounds.iter()),
        syn::Type::ImplTrait(t) => bounds_in(w, env, t.bounds.iter()),
        syn::Type::BareFn(f) => {
            let params = f.inputs.iter().map(|a| lower(&a.ty)).collect();
            let ret = match &f.output {
                ReturnType::Type(_, t) => lower(t),
                ReturnType::Default => Ty::Unknown,
            };
            Ty::Fn(params, Box::new(ret))
        }
        _ => Ty::Unknown,
    }
}

fn bounds_in<'a>(w: &World, env: &Env, bounds: impl Iterator<Item = &'a syn::TypeParamBound>) -> Ty {
    let mut out = Ty::Unknown;
    for b in bounds {
        if let syn::TypeParamBound::Trait(tb) = b {
            out = merge_bound(out, fn_bound(w, env.module, env.subst, env.self_ty, &tb.path));
        }
    }
    out
}

fn flatten(tree: &syn::UseTree, prefix: &mut Vec<String>, out: &mut Vec<(Vec<String>, Option<String>)>) {
    match tree {
        syn::UseTree::Path(p) => {
            prefix.push(p.ident.to_string());
            flatten(&p.tree, prefix, out);
            prefix.pop();
        }
        syn::UseTree::Name(n) => {
            let mut path = prefix.clone();
            path.push(n.ident.to_string());
            out.push((path, Some(n.ident.to_string())));
        }
        syn::UseTree::Rename(r) => {
            let mut path = prefix.clone();
            path.push(r.ident.to_string());
            out.push((path, Some(r.rename.to_string())));
        }
        syn::UseTree::Glob(_) => out.push((prefix.clone(), None)),
        syn::UseTree::Group(g) => {
            for t in &g.items {
                flatten(t, prefix, out);
            }
        }
    }
}
