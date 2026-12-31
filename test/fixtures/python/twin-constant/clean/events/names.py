READY_EVENT = "worker:ready"
CONTENT_TYPE = "application/json"
# A tuple is no name for the first of its values.
SIDES = "side-left", "side-right"


def announce(send):
    ready_now = "worker:ready"
    send(ready_now, CONTENT_TYPE)
