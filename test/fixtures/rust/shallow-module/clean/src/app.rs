use crate::tools::{self, Level, Mode, Options, Reply, Request};

pub fn run(request: Request, options: Options, level: Level, mode: Mode) -> Reply {
    let name = tools::parse(&request.name);
    let _ = (options.verbose, matches!(level, Level::High), matches!(mode, Mode::Write));
    let _ = (tools::format(tools::load(&name)), tools::save(&name));
    Reply { size: name.len() }
}
