//! The core: shapes, their store and errors.
pub mod error;
pub mod shapes;
mod store;

pub use store::Store;

/// Generated at build time; the frontend notes it and reads nothing.
pub mod generated {
    include!(concat!(env!("OUT_DIR"), "/generated.rs"));
}

pub const LIMIT: usize = 8;
pub static mut COUNTER: u32 = 0;
pub type Id = u64;

macro_rules! getter {
    ($name:ident) => {
        pub fn $name() -> u32 {
            1
        }
    };
}

getter!(one);

#[cfg(test)]
mod tests {
    #[test]
    fn limit() {
        assert_eq!(super::LIMIT, 8);
    }
}
