from collections import OrderedDict


class Shelf:
    """Keeps entries in an ordered map, up to a limit."""

    def __init__(self, limit):
        self.entries = OrderedDict()
        self.limit = limit

    def read_entry(self, key):
        entry = self.entries.get(key)
        if entry is not None:
            self.entries.move_to_end(key)
        return entry

    def write_entry(self, key, entry):
        self.entries[key] = entry
        self.entries.move_to_end(key)
        while len(self.entries) > self.limit:
            self.entries.popitem(last=False)

    def list_entries(self, prefix):
        keys = []
        for key in self.entries:
            if key.startswith(prefix):
                keys.append(key)
        keys.sort()
        return keys

    def drop_entry(self, key):
        dropped = self.entries.pop(key, None) is not None
        if dropped and not self.entries:
            print("memory shelf: empty after dropping", key)
        return dropped
