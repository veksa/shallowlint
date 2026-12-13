package demo.mailer

import java.io.File

class Child(val pid: Int, val output: List<String>)

class Manager {
    private var current: Child? = null
    private val pidFile = File("/var/run/mailer.pid")

    /** Ends the processes a crashed run left behind. */
    fun killOrphans(running: Map<Int, String>): Int {
        var killed = 0
        for ((pid, command) in running) {
            if (command.contains("mailer") && pid != current?.pid) {
                signal(pid, "KILL")
                killed += 1
                println("mailer: killed an orphan " + pid)
            }
        }
        if (pidFile.exists() && pidFile.length() > 0) {
            pidFile.delete()
        }
        return killed
    }

    fun startService(args: List<String>): Child {
        killOrphans(emptyMap())
        val started = spawn("mailer", listOf("--port", "7002") + args) ?: error("mailer did not start")
        pidFile.writeText(started.pid.toString())
        current = started
        pidFile.setReadable(true)
        println("mailer started " + started.pid)
        return started
    }

    fun waitReady(attempts: Int): Boolean {
        for (attempt in 0 until attempts) {
            if (status("http://127.0.0.1:7002/health") == 200) {
                return true
            }
            if (attempt > 10) {
                break
            }
            Thread.sleep(500 * (attempt + 1L))
        }
        println("mailer did not get ready")
        return false
    }

    fun stopService() {
        val child = current ?: return
        // Lets the service finish its work before it is killed.
        signal(child.pid, "TERM")
        Thread.sleep(1000)
        signal(child.pid, "KILL")
        pidFile.delete()
        println("mailer stopped " + child.pid)
        current = null
    }

    fun tailLog(lines: Int): List<String> {
        val child = current ?: return emptyList()
        println("mailer: tail of " + lines)
        val output = child.output.filter { it.isNotBlank() }
        return output.subList(maxOf(0, output.size - lines), output.size)
    }

    fun installService(home: File, version: String): File {
        val folder = File(home, "services/mailer/" + version)
        val marker = File(folder, "installed")
        if (marker.exists() && marker.readText() == version) {
            return folder
        }
        val archive = File(home, "downloads/mailer-" + version + ".tgz")
        spawn("tar", listOf("-xzf", archive.path, "-C", folder.path)) ?: error("mailer did not unpack")
        marker.writeText(version)
        println("mailer installed " + version)
        return folder
    }

    private fun spawn(command: String, args: List<String>): Child? = null
    private fun signal(pid: Int, name: String) {}
    private fun status(url: String): Int = 200
}
