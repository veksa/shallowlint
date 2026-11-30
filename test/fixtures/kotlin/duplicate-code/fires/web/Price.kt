package demo.web

data class Line(val price: Double, val count: Int, val discount: Double)

// Copied into app with other names: the same body.
fun totalOf(lines: List<Line>, tax: Double): Double {
    var total = 0.0
    for (line in lines) {
        val cost = line.price * line.count
        total += if (line.discount > 0) cost - cost * line.discount else cost
    }
    if (total > 1000) {
        total -= 50
    }
    return Math.round(total * (1 + tax) * 100) / 100.0
}
