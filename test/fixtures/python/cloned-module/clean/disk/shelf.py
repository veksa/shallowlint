import json
import os


class Shelf:
    """Keeps one JSON file per entry."""

    def __init__(self, folder):
        self.folder = folder

    def read_entry(self, key):
        try:
            with open(os.path.join(self.folder, key + ".json")) as source:
                return json.load(source)
        except (OSError, ValueError):
            return None

    def write_entry(self, key, entry):
        with open(os.path.join(self.folder, key + ".json"), "w") as out:
            json.dump(entry, out, indent=2, sort_keys=True)

    def list_entries(self, prefix):
        names = [name for name in os.listdir(self.folder) if name.endswith(".json")]
        return sorted(name[: -len(".json")] for name in names if name.startswith(prefix))

    def drop_entry(self, key):
        if self.read_entry(key) is None:
            return False
        os.remove(os.path.join(self.folder, key + ".json"))
        return True
