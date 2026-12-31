package registry

var commands = map[string]func() error{}

func Register(name string, run func() error) { commands[name] = run }

func Run(name string) error { return commands[name]() }
