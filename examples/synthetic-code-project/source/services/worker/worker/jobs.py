from .util import chunk


def run_job(names: list[str]) -> int:
    return sum(len(batch) for batch in chunk(names, 5))
