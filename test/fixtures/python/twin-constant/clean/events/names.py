READY_EVENT = "worker:ready"
CONTENT_TYPE = "application/json"


def announce(send):
    ready_now = "worker:ready"
    send(ready_now, CONTENT_TYPE)
