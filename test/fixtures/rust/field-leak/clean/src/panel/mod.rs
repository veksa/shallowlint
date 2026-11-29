use crate::engine::{Badge, Meter};

pub fn show(meter: &Meter, badge: &Badge) -> u32 {
    meter.reading + meter.reading + badge.id + badge.id
}

pub fn rename(badge: &mut Badge) {
    badge.name = String::from("panel");
}
