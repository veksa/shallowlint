from dataclasses import dataclass


@dataclass
class Line:
    cost: float
    amount: int
    rebate: float


# The shape of total_of, other fields: not a copy.
def cart_total(rows: list[Line], rate: float) -> float:
    sum_ = 0.0
    for row in rows:
        if row.amount == 0:
            continue
        value = row.cost * row.amount
        sum_ += value - value * row.rebate if row.rebate > 0 else value
    if sum_ > 250:
        sum_ -= 10
    return round(sum_ * (1 + rate) * 100) / 100
