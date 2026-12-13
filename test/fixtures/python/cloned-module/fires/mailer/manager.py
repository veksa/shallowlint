import os
import time

PID_FILE = "/var/run/mailer.pid"
current = None


def kill_orphans(running):
    """Ends the processes a crashed run left behind."""
    killed = 0
    for pid, command in running.items():
        if "mailer" in command and (current is None or pid != current["pid"]):
            signal(pid, "KILL")
            killed += 1
            print("mailer: killed an orphan", pid)
    if os.path.exists(PID_FILE) and os.path.getsize(PID_FILE) > 0:
        os.remove(PID_FILE)
    return killed


def start_service(args):
    global current
    kill_orphans({})
    started = spawn("mailer", ["--port", "7002", *args])
    if started is None:
        raise RuntimeError("mailer did not start")
    with open(PID_FILE, "w") as out:
        out.write(str(started["pid"]))
    current = started
    print("mailer started", started["pid"])
    return started


def wait_ready(attempts):
    for attempt in range(attempts):
        if status("http://127.0.0.1:7002/health") == 200:
            return True
        if attempt > 10:
            break
        time.sleep(500 * (attempt + 1) / 1000)
    print("mailer did not get ready")
    return False


def stop_service():
    global current
    if current is None:
        return
    # Lets the service finish its work before it is killed.
    signal(current["pid"], "TERM")
    time.sleep(1)
    signal(current["pid"], "KILL")
    os.remove(PID_FILE)
    print("mailer stopped", current["pid"])
    current = None


def tail_log(lines):
    if current is None:
        return []
    print("mailer: tail of", lines)
    output = [line for line in current["output"] if line.strip() != ""]
    return output[max(0, len(output) - lines):]


def install_service(home, version):
    folder = os.path.join(home, "services", "mailer", version)
    marker = os.path.join(folder, "installed")
    if os.path.exists(marker) and open(marker).read() == version:
        return folder
    unpack = spawn("tar", ["-xzf", os.path.join(home, "downloads", "mailer-" + version + ".tgz"), "-C", folder])
    if unpack is None:
        raise RuntimeError("mailer did not unpack")
    with open(marker, "w") as out:
        out.write(version)
    print("mailer installed", version)
    return folder


def spawn(command, args):
    return {"pid": 1, "output": []}


def signal(pid, name):
    pass


def status(url):
    return 200
