func b() -> Int {
    counter + hooks.count + limit + (Registry.active?.count ?? 0) + Registry.seen.count + Registry.id
}
