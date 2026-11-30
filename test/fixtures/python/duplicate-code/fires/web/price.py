from dataclasses import dataclass


@dataclass
class Line:
    price: float
    count: int
    discount: float


# Copied into app with other names: the same body.
def total_of(lines: list[Line], tax: float) -> float:
    total = 0.0
    for line in lines:
        if line.count == 0:
            continue
        cost = line.price * line.count
        total += cost - cost * line.discount if line.discount > 0 else cost
    if total > 1000:
        total -= 50
    return round(total * (1 + tax) * 100) / 100
