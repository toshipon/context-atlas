import os

from worker.jobs import run_job
from . import util


def main() -> None:
    for batch in util.chunk(os.listdir("."), 10):
        run_job(batch)
