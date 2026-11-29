package demo.app

import demo.tools.close
import demo.tools.format
import demo.tools.load
import demo.tools.lock
import demo.tools.open
import demo.tools.parse
import demo.tools.save
import demo.tools.unlock

fun main() {
    val name = parse(" a ")
    println(format(load(name)) + save(name) + open(name) + close(name) + lock(name) + unlock(name))
}
