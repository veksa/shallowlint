import logging
import sys

# It fills its table and sets logging up for the function below, and does nothing by itself: no script, so it can go.
SEEN: list[str] = []
SEEN.append("ann")
sys.path.insert(0, "lib")
logging.basicConfig(level="INFO")
log = logging.getLogger(__name__)


def audit(name: str) -> bool:
    log.info("audit %s", name)
    return name in SEEN
