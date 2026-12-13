package demo.indexer

import java.io.File

class Child(val pid: Int, val output: List<String>)

class Manager {
    private var current: Child? = null
    private val pidFile = File("/var/run/indexer.pid")

    /** Ends the processes a crashed run left behind. */
    fun killOrphans(running: Map<Int, String>): Int {
        var killed = 0
        for ((pid, command) in running) {
            if (command.contains("indexer") && pid != current?.pid) {
                signal(pid, "KILL")
                killed += 1
            }
        }
        if (pidFile.exists() && pidFile.length() > 0) {
            pidFile.delete()
        }
        return killed
    }

    fun startService(args: List<String>): Child {
        killOrphans(emptyMap())
        val started = spawn("indexer", listOf("--port", "7001") + args) ?: error("indexer did not start")
        pidFile.writeText(started.pid.toString())
        current = started
        println("indexer started " + started.pid)
        return started
    }

    fun waitReady(attempts: Int): Boolean {
        for (attempt in 0 until attempts) {
            if (status("http://127.0.0.1:7001/health") == 200) {
                return true
            }
            Thread.sleep(250 * (attempt + 1L))
        }
        println("indexer did not get ready")
        return false
    }

    fun stopService() {
        val child = current ?: return
        signal(child.pid, "KILL")
        pidFile.delete()
        println("indexer stopped " + child.pid)
        current = null
    }

    fun tailLog(lines: Int): List<String> {
        val child = current ?: return emptyList()
        val output = child.output.filter { it.isNotBlank() }
        return output.subList(maxOf(0, output.size - lines), output.size)
    }

    fun installService(home: File, version: String): File {
        val folder = File(home, "services/indexer/" + version)
        val marker = File(folder, "installed")
        if (marker.exists() && marker.readText() == version) {
            return folder
        }
        val archive = File(home, "downloads/indexer-" + version + ".tgz")
        spawn("tar", listOf("-xzf", archive.path, "-C", folder.path)) ?: error("indexer did not unpack")
        marker.writeText(version)
        return folder
    }

    private fun spawn(command: String, args: List<String>): Child? = null
    private fun signal(pid: Int, name: String) {}
    private fun status(url: String): Int = 200
}
