//! Types as far as the model needs them: enough to find the item behind `a.b.c()`. The repository's own types are
//! `Adt`; std containers, smart pointers and locks are known by name, so `self.items.lock().unwrap().get(id)` still
//! reaches the element type; everything else is `Unknown`, and a member of an unknown type is not guessed.

use crate::tree::DefId;

#[derive(Clone, Copy, PartialEq, Eq, Debug)]
pub enum Std {
    Option,
    Result,
    /// Vec, VecDeque, slices, arrays, sets: one element type.
    Seq,
    /// HashMap, BTreeMap and the like: key and value.
    Map,
    /// Box, Rc, Arc, Pin, Cow, LazyLock: deref to the inner type.
    Ptr,
    Weak,
    /// Mutex, RwLock, RefCell: `lock()`, `read()`, `borrow_mut()` reach the inner type.
    Lock,
    Cell,
    /// OnceCell, OnceLock: `get()` is an Option.
    Once,
    Iter,
    /// An Entry of a map: `or_insert…` gives the value.
    Entry,
}

#[derive(Clone, Debug, PartialEq)]
pub enum Ty {
    Unknown,
    Adt(DefId, Vec<Ty>),
    /// A trait object or a generic bounded by traits of the repository.
    Dyn(Vec<DefId>),
    Tuple(Vec<Ty>),
    Std(Std, Vec<Ty>),
    /// Closures, fn pointers and `Fn` bounds: parameters and result.
    Fn(Vec<Ty>, Box<Ty>),
    /// A path naming a function or method, before the call.
    FnDef(DefId, Option<Box<Ty>>),
    /// A lock's result: `unwrap()`, `expect()`, `?` and `.await` keep it; members are the inner type's.
    Guard(Box<Ty>),
}

impl Ty {
    pub fn arg(&self, i: usize) -> Ty {
        match self {
            Ty::Std(_, args) | Ty::Adt(_, args) => args.get(i).cloned().unwrap_or(Ty::Unknown),
            _ => Ty::Unknown,
        }
    }

    pub fn std(kind: Std, args: Vec<Ty>) -> Ty {
        Ty::Std(kind, args)
    }

    pub fn is_unknown(&self) -> bool {
        matches!(self, Ty::Unknown)
    }
}

/// Peels smart pointers and guards: the type whose members `.x` reaches.
pub fn deref(ty: &Ty) -> Ty {
    let mut current = ty.clone();
    for _ in 0..8 {
        current = match current {
            Ty::Std(Std::Ptr, args) => args.into_iter().next().unwrap_or(Ty::Unknown),
            Ty::Guard(inner) => *inner,
            other => return other,
        };
    }
    current
}

/// A std type by the last segment of its path, for paths that do not name an item of the repository.
pub fn std_kind(name: &str) -> Option<Std> {
    Some(match name {
        "Option" => Std::Option,
        "Result" => Std::Result,
        "Vec" | "VecDeque" | "HashSet" | "BTreeSet" | "IndexSet" | "BinaryHeap" | "SmallVec" | "LinkedList"
        | "BTreeSet2" => Std::Seq,
        "HashMap" | "BTreeMap" | "IndexMap" | "DashMap" | "FxHashMap" | "AHashMap" => Std::Map,
        "Box" | "Rc" | "Arc" | "Pin" | "Cow" | "LazyLock" | "LazyCell" | "Lazy" | "ManuallyDrop" | "Ref" | "RefMut"
        | "MutexGuard" | "RwLockReadGuard" | "RwLockWriteGuard" | "ArcSwap" | "Owned" | "Shared" | "State" | "Data"
        | "Extension" => Std::Ptr,
        "Weak" => Std::Weak,
        "Mutex" | "RwLock" | "RefCell" | "ReentrantMutex" | "FairMutex" => Std::Lock,
        "Cell" => Std::Cell,
        "OnceCell" | "OnceLock" => Std::Once,
        _ => return None,
    })
}

/// Methods that change the receiver in place: a call through a field makes the field `mutate`.
pub fn is_mutator(name: &str) -> bool {
    matches!(
        name,
        "push"
            | "push_back"
            | "push_front"
            | "push_str"
            | "insert"
            | "remove"
            | "clear"
            | "extend"
            | "extend_from_slice"
            | "append"
            | "pop"
            | "pop_back"
            | "pop_front"
            | "retain"
            | "retain_mut"
            | "drain"
            | "truncate"
            | "sort"
            | "sort_by"
            | "sort_by_key"
            | "sort_unstable"
            | "sort_unstable_by"
            | "sort_unstable_by_key"
            | "dedup"
            | "dedup_by"
            | "dedup_by_key"
            | "reverse"
            | "swap"
            | "swap_remove"
            | "resize"
            | "fill"
            | "take"
            | "replace"
            | "set"
            | "store"
            | "fetch_add"
            | "fetch_sub"
            | "fetch_or"
            | "fetch_and"
            | "fetch_xor"
            | "fetch_max"
            | "fetch_min"
            | "fetch_update"
            | "swap_with"
            | "entry"
            | "get_mut"
            | "iter_mut"
            | "values_mut"
            | "first_mut"
            | "last_mut"
            | "get_or_insert"
            | "get_or_insert_with"
            | "insert_with"
            | "or_insert"
            | "or_insert_with"
            | "or_default"
            | "split_off"
            | "rotate_left"
            | "rotate_right"
            | "as_mut"
            | "borrow_mut"
            | "get_or_init"
            | "send"
            | "try_send"
            | "send_replace"
            | "send_modify"
            | "abort"
            | "shrink_to_fit"
            | "reserve"
    )
}

/// Methods that hand the receiver on without changing it: a mutator after them still changes the field.
pub fn is_passthrough(name: &str) -> bool {
    matches!(
        name,
        "lock"
            | "write"
            | "read"
            | "try_lock"
            | "try_write"
            | "try_read"
            | "blocking_lock"
            | "blocking_write"
            | "blocking_read"
            | "unwrap"
            | "expect"
            | "unwrap_or_else"
            | "as_deref_mut"
            | "deref_mut"
            | "unwrap_unchecked"
            | "lock_arc"
            | "upgradable_read"
            | "ok"
            | "map_err"
            | "unwrap_or_default"
            | "into_inner"
            | "as_mut"
            | "borrow_mut"
            | "get_mut"
            | "entry"
            | "iter_mut"
            | "values_mut"
            | "last_mut"
            | "first_mut"
    )
}

/// Element type of a `for` loop over a value of this type.
pub fn element(ty: &Ty) -> Ty {
    match deref(ty) {
        Ty::Std(Std::Seq, args) | Ty::Std(Std::Iter, args) | Ty::Std(Std::Option, args) => {
            args.into_iter().next().unwrap_or(Ty::Unknown)
        }
        Ty::Std(Std::Map, args) => Ty::Tuple(args),
        _ => Ty::Unknown,
    }
}

/// Parameter types of a closure passed to a std method.
pub fn closure_params(recv: &Ty, name: &str) -> Option<Vec<Ty>> {
    let recv = deref(recv);
    let t = recv.arg(0);
    match &recv {
        Ty::Std(Std::Iter, _) | Ty::Std(Std::Seq, _) => match name {
            "map" | "filter" | "for_each" | "any" | "all" | "find" | "position" | "filter_map" | "flat_map"
            | "take_while" | "skip_while" | "inspect" | "max_by_key" | "min_by_key" | "find_map" | "map_while"
            | "partition" | "retain" | "sort_by_key" | "sort_by_cached_key" | "group_by" | "chunk_by"
            | "is_sorted_by_key" | "retain_mut" | "try_for_each" | "rposition" => Some(vec![t]),
            "sort_by" | "max_by" | "min_by" | "sort_unstable_by" | "dedup_by" => Some(vec![t.clone(), t]),
            "fold" | "try_fold" => Some(vec![Ty::Unknown, t]),
            _ => None,
        },
        Ty::Std(Std::Map, args) => match name {
            "retain" => {
                Some(vec![args.first().cloned().unwrap_or(Ty::Unknown), args.get(1).cloned().unwrap_or(Ty::Unknown)])
            }
            _ => None,
        },
        Ty::Std(Std::Option, _) => match name {
            "map" | "and_then" | "filter" | "is_some_and" | "is_none_or" | "inspect" | "take_if" | "map_or"
            | "map_or_else" => Some(vec![t]),
            _ => None,
        },
        Ty::Std(Std::Result, args) => match name {
            "map" | "and_then" | "is_ok_and" | "inspect" | "map_or" | "map_or_else" => Some(vec![t]),
            "map_err" | "or_else" | "unwrap_or_else" | "is_err_and" | "inspect_err" => {
                Some(vec![args.get(1).cloned().unwrap_or(Ty::Unknown)])
            }
            _ => None,
        },
        Ty::Std(Std::Entry, args) => match name {
            "and_modify" => Some(vec![args.get(1).cloned().unwrap_or(Ty::Unknown)]),
            _ => None,
        },
        Ty::Std(Std::Lock, _) | Ty::Std(Std::Once, _) | Ty::Std(Std::Cell, _) => None,
        _ => None,
    }
}

/// The result of a std method on a std type; `ret` is the result of the closure argument, when there is one.
pub fn std_method(recv: &Ty, name: &str, ret: Option<&Ty>) -> Ty {
    if matches!(name, "clone" | "to_owned" | "as_ref" | "borrow" | "by_ref" | "as_deref") {
        return recv.clone();
    }
    if let Ty::Guard(inner) = recv {
        return match name {
            "unwrap" | "expect" | "unwrap_or_else" | "ok" | "map_err" | "unwrap_or_default" => recv.clone(),
            _ => std_method(&deref(inner), name, ret),
        };
    }
    let recv = match recv {
        Ty::Std(Std::Ptr, _) => match name {
            "upgrade" | "downgrade" => return Ty::Unknown,
            _ => deref(recv),
        },
        other => other.clone(),
    };
    let t = recv.arg(0);
    let closure = || ret.cloned().unwrap_or(Ty::Unknown);
    match &recv {
        Ty::Std(Std::Option, _) => match name {
            "unwrap" | "expect" | "unwrap_or" | "unwrap_or_else" | "unwrap_or_default" | "unwrap_unchecked"
            | "get_or_insert" | "get_or_insert_with" | "insert" => t,
            "take" | "replace" | "cloned" | "copied" | "or" | "or_else" | "filter" | "xor" | "as_mut" | "take_if"
            | "inspect" | "as_deref_mut" => recv.clone(),
            "map" => Ty::std(Std::Option, vec![closure()]),
            "and_then" => closure(),
            "map_or" | "map_or_else" => closure(),
            "ok_or" | "ok_or_else" => Ty::std(Std::Result, vec![t, Ty::Unknown]),
            "iter" | "iter_mut" | "into_iter" => Ty::std(Std::Iter, vec![t]),
            "zip" => Ty::std(Std::Option, vec![Ty::Tuple(vec![t, Ty::Unknown])]),
            _ => Ty::Unknown,
        },
        Ty::Std(Std::Result, args) => match name {
            "unwrap" | "expect" | "unwrap_or" | "unwrap_or_else" | "unwrap_or_default" | "unwrap_unchecked"
            | "context" | "with_context" | "wrap_err" | "wrap_err_with" => {
                if matches!(name, "context" | "with_context" | "wrap_err" | "wrap_err_with") {
                    recv.clone()
                } else {
                    t
                }
            }
            "unwrap_err" | "expect_err" => args.get(1).cloned().unwrap_or(Ty::Unknown),
            "ok" => Ty::std(Std::Option, vec![t]),
            "err" => Ty::std(Std::Option, vec![args.get(1).cloned().unwrap_or(Ty::Unknown)]),
            "map" => Ty::std(Std::Result, vec![closure(), args.get(1).cloned().unwrap_or(Ty::Unknown)]),
            "map_err" | "or_else" | "inspect" | "inspect_err" | "as_mut" | "cloned" | "copied" => recv.clone(),
            "and_then" | "map_or" | "map_or_else" => closure(),
            "iter" | "into_iter" => Ty::std(Std::Iter, vec![t]),
            _ => Ty::Unknown,
        },
        Ty::Std(Std::Seq, _) => match name {
            "iter" | "iter_mut" | "into_iter" | "drain" | "chunks" | "windows" | "values" => {
                Ty::std(Std::Iter, vec![t])
            }
            "get"
            | "get_mut"
            | "first"
            | "last"
            | "first_mut"
            | "last_mut"
            | "pop"
            | "pop_front"
            | "pop_back"
            | "front"
            | "back"
            | "front_mut"
            | "back_mut"
            | "peek"
            | "binary_search_by_key" => Ty::std(Std::Option, vec![t]),
            "remove" | "swap_remove" => t,
            "split_off" | "to_vec" => recv.clone(),
            _ => Ty::Unknown,
        },
        Ty::Std(Std::Map, args) => {
            let k = args.first().cloned().unwrap_or(Ty::Unknown);
            let v = args.get(1).cloned().unwrap_or(Ty::Unknown);
            match name {
                "get" | "get_mut" | "remove" | "insert" => Ty::std(Std::Option, vec![v]),
                "values" | "values_mut" | "into_values" => Ty::std(Std::Iter, vec![v]),
                "keys" | "into_keys" => Ty::std(Std::Iter, vec![k]),
                "iter" | "iter_mut" | "into_iter" | "drain" => Ty::std(Std::Iter, vec![Ty::Tuple(vec![k, v])]),
                "entry" => Ty::std(Std::Entry, vec![k, v]),
                "get_key_value" | "remove_entry" => Ty::std(Std::Option, vec![Ty::Tuple(vec![k, v])]),
                _ => Ty::Unknown,
            }
        }
        Ty::Std(Std::Entry, args) => match name {
            "or_insert" | "or_insert_with" | "or_default" | "or_insert_with_key" => {
                args.get(1).cloned().unwrap_or(Ty::Unknown)
            }
            "and_modify" => recv.clone(),
            _ => Ty::Unknown,
        },
        Ty::Std(Std::Iter, _) => match name {
            "map" => Ty::std(Std::Iter, vec![closure()]),
            "filter_map" | "map_while" => Ty::std(Std::Iter, vec![closure().arg(0)]),
            "flat_map" => Ty::std(Std::Iter, vec![element(&closure())]),
            "flatten" => Ty::std(Std::Iter, vec![element(&t)]),
            "filter" | "rev" | "skip" | "take" | "peekable" | "cloned" | "copied" | "chain" | "inspect"
            | "skip_while" | "take_while" | "step_by" | "fuse" | "cycle" | "by_ref" => recv.clone(),
            "enumerate" => Ty::std(Std::Iter, vec![Ty::Tuple(vec![Ty::Unknown, t])]),
            "zip" => Ty::std(Std::Iter, vec![Ty::Tuple(vec![t, Ty::Unknown])]),
            "next" | "last" | "find" | "max_by_key" | "min_by_key" | "max_by" | "min_by" | "nth" | "max" | "min"
            | "next_back" | "peek" | "reduce" => Ty::std(Std::Option, vec![t]),
            "find_map" => closure(),
            "collect" => Ty::std(Std::Seq, vec![t]),
            _ => Ty::Unknown,
        },
        Ty::Std(Std::Lock, _) => match name {
            "lock" | "read" | "write" | "try_lock" | "try_read" | "try_write" | "borrow" | "borrow_mut"
            | "blocking_lock" | "blocking_read" | "blocking_write" | "lock_arc" | "upgradable_read" | "try_borrow"
            | "try_borrow_mut" => Ty::Guard(Box::new(t)),
            "get_mut" | "into_inner" => t,
            _ => Ty::Unknown,
        },
        Ty::Std(Std::Cell, _) => match name {
            "get" | "take" | "replace" | "into_inner" | "get_mut" => t,
            _ => Ty::Unknown,
        },
        Ty::Std(Std::Once, _) => match name {
            "get" | "get_mut" => Ty::std(Std::Option, vec![t]),
            "get_or_init" | "get_or_try_init" | "wait" => t,
            _ => Ty::Unknown,
        },
        Ty::Std(Std::Weak, _) => match name {
            "upgrade" => Ty::std(Std::Option, vec![Ty::std(Std::Ptr, vec![t])]),
            _ => Ty::Unknown,
        },
        _ => Ty::Unknown,
    }
}
