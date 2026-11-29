package demo.app

import demo.tools.Level
import demo.tools.Mode
import demo.tools.Options
import demo.tools.Reply
import demo.tools.Request
import demo.tools.format
import demo.tools.load
import demo.tools.parse
import demo.tools.save

fun main() {
    val request = Request(parse(" a "))
    val reply = Reply(load(request.name))
    val options = Options(save(request.name))
    println(format(reply.size) + options.verbose + Level.LOW + Mode.READ)
}
