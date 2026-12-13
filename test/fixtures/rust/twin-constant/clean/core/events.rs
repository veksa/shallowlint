pub const READY_EVENT: &str = "worker:ready";

pub fn announce(send: impl Fn(&str)) {
    send("worker:ready");
}

#[cfg(test)]
mod tests {
    #[test]
    fn names() {
        assert_eq!(super::READY_EVENT, "worker:ready");
    }
}
