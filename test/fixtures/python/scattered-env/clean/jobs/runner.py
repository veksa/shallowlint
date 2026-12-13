import os

from api.settings import STAGE


def cache():
    return os.environ["HOME"] + "/.cache" + STAGE
