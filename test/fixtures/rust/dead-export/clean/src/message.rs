use std::time::Duration;

use serde_json::{json, Value};
use tokio::sync::mpsc::Receiver;

// Names in macro bodies of their own grammar: a key, a value, a call and its argument, an arm, a guard, a type.
pub const KIND: &str = "kind";
pub const GUEST: &str = "guest";
pub const TABLES: u32 = 4;
pub const TAKEN: u32 = 3;
pub const PAUSE: Duration = Duration::from_secs(1);
pub const CROWD: u32 = 100;
pub const DOORS: &str = "front,back";

pub struct Seat {
    pub row: u32,
}

pub fn seats(tables: u32) -> u32 {
    tables * 4
}

pub fn seated(guest: u32) -> bool {
    matches!(guest, 1.. if guest < CROWD)
}

pub fn leave() {}

macro_rules! size {
    ($type:ty) => {
        std::mem::size_of::<$type>()
    };
}

// The items this body declares are not in the model, but what it names is used.
lazy_static::lazy_static! {
    static ref DOOR_LIST: Vec<&'static str> = DOORS.split(',').collect();
}

pub fn message(row: u32) -> Value {
    json!({
        KIND: "table",
        "guests": [{ "kind": GUEST, "row": row }],
        "seats": { "free": crate::message::seats(TABLES), "taken": TAKEN, "size": size!(Seat) },
    })
}

pub async fn wait(mut guests: Receiver<u32>) {
    loop {
        tokio::select! {
            biased;
            _ = tokio::time::sleep(PAUSE) => break,
            Some(guest) = guests.recv(), if !guests.is_closed() => {
                if !seated(guest) {
                    continue;
                }
            }
            else => leave(),
        }
    }
}
