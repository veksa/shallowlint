package demo.store

import demo.sync.Sync

// Each class takes the other in its constructor: neither can be built first, though both use the other only in methods.
class Store(private val sync: Sync) {
    fun save() = sync.push()
}
