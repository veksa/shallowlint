def respond(write):
    local_name = "worker-ready-local"
    write("application/json", "password", local_name)
    write("side-left")
