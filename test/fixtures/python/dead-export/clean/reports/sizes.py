"""Counts the late pages: `python3 reports/sizes.py`."""
import json
import sys
from pathlib import Path

root = Path(__file__).parent
late = 0
# Nothing imports it, and it calls nothing of this code: it is run by its path.
for page in sorted(root.glob("*.json")):
    late += len(json.loads(page.read_text())) > 3
print("late", late)
sys.exit(late > 0)
