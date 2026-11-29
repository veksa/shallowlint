func header(_ counter: Counter, _ session: Session) -> String {
    session.user + String(counter.count)
}
