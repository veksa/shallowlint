package demo.app

data class Line(val price: Double, val count: Int, val discount: Double)

// The copy.
fun cartTotal(rows: List<Line>, rate: Double): Double {
    var sum = 0.0
    for (row in rows) {
        val value = row.price * row.count
        sum += if (row.discount > 0) value - value * row.discount else value
    }
    if (sum > 250) {
        sum -= 10
    }
    return Math.round(sum * (1 + rate) * 100) / 100.0
}
