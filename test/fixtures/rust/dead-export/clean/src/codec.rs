// Only the generated code calls it.
pub struct Packed(pub Vec<u8>);

pub fn pack(value: u32) -> Packed {
    Packed(value.to_be_bytes().to_vec())
}
