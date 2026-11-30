pub struct Line {
    pub cost: f64,
    pub amount: u32,
    pub rebate: f64,
}

// The shape of total_of, other fields: not a copy.
pub fn cart_total(rows: &[Line], rate: f64) -> f64 {
    let mut sum = 0.0;
    for row in rows {
        let value = row.cost * f64::from(row.amount);
        sum += if row.rebate > 0.0 { value - value * row.rebate } else { value };
    }
    if sum > 250.0 {
        sum -= 10.0;
    }
    (sum * (1.0 + rate) * 100.0).round() / 100.0
}
