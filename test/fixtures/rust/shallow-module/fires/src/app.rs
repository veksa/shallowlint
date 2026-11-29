use crate::tools;

pub fn run() {
    let name = tools::parse(" a ");
    println!(
        "{} {} {} {} {} {:?}",
        tools::format(tools::load(&name)),
        tools::save(&name),
        tools::open(&name),
        tools::close(&name),
        tools::lock(&name),
        tools::unlock(&name)
    );
}
