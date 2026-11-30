package demo.app

data class Line(val cost: Double, val amount: Int, val rebate: Double)

// The shape of totalOf, other fields: not a copy.
fun cartTotal(rows: List<Line>, rate: Double): Double {
    var sum = 0.0
    for (row in rows) {
        val value = row.cost * row.amount
        sum += if (row.rebate > 0) value - value * row.rebate else value
    }
    if (sum > 250) {
        sum -= 10
    }
    return Math.round(sum * (1 + rate) * 100) / 100.0
}
