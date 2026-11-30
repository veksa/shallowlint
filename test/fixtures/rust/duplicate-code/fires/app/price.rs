pub struct Line {
    pub price: f64,
    pub count: u32,
    pub discount: f64,
}

// The copy.
pub fn cart_total(rows: &[Line], rate: f64) -> f64 {
    let mut sum = 0.0;
    for row in rows {
        let value = row.price * f64::from(row.count);
        sum += if row.discount > 0.0 { value - value * row.discount } else { value };
    }
    if sum > 250.0 {
        sum -= 10.0;
    }
    (sum * (1.0 + rate) * 100.0).round() / 100.0
}
