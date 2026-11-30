from dataclasses import dataclass


@dataclass
class Line:
    price: float
    count: int
    discount: float


# The copy.
def cart_total(rows: list[Line], rate: float) -> float:
    sum_ = 0.0
    for row in rows:
        if row.count == 0:
            continue
        value = row.price * row.count
        sum_ += value - value * row.discount if row.discount > 0 else value
    if sum_ > 250:
        sum_ -= 10
    return round(sum_ * (1 + rate) * 100) / 100
