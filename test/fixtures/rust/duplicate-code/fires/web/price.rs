pub struct Line {
    pub price: f64,
    pub count: u32,
    pub discount: f64,
}

// Copied into app with other names: the same body.
pub fn total_of(lines: &[Line], tax: f64) -> f64 {
    let mut total = 0.0;
    for line in lines {
        let cost = line.price * f64::from(line.count);
        total += if line.discount > 0.0 { cost - cost * line.discount } else { cost };
    }
    if total > 1000.0 {
        total -= 50.0;
    }
    (total * (1.0 + tax) * 100.0).round() / 100.0
}
