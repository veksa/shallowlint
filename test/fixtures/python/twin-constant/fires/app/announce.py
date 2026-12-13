def announce(send):
    # Written again instead of imported.
    send("worker:ready")
    send("topic.alerts", "jobs-default")
