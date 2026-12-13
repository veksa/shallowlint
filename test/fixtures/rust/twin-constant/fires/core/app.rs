// Written again instead of used from events.
pub fn announce(send: impl Fn(&str)) {
    send("jobs-default");
}
