package demo.sync

import demo.store.Store

class Sync(private val store: Store) {
    fun push() = Unit

    fun pull() = store.save()
}
