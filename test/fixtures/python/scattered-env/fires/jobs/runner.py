import os


def stage():
    return os.getenv("APP_STAGE", "dev")
