use crate::engine::{Badge, Meter, Port};

pub fn show(meter: &Meter, badge: &Badge) -> u32 {
    meter.reading + meter.reading + badge.id + badge.id
}

pub fn channel(port: &Port) -> u32 {
    port.handle + port.handle
}

pub fn rename(badge: &mut Badge) {
    badge.name = String::from("panel");
}
