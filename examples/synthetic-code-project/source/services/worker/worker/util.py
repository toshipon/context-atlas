def chunk(items: list[str], size: int) -> list[list[str]]:
    return [items[start : start + size] for start in range(0, len(items), size)]


def looks_like_sku(value: str) -> bool:
    return len(value) == 8 and value[3] == "-"
