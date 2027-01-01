package clones

// envRead is a read or a write of an environment variable: its key, and what the code falls back to or compares it
// with right where it reads it.
type envRead struct {
	key          string
	fallback     string
	hasFallback  bool
	compare      string
	write        bool
	line, column int
	// at is the token of the key where it is a string; 0 for `process.env.KEY`.
	at int
}

// envReads finds the environment variables a file reads or sets, with a literal key:
//
//   - TypeScript and JavaScript: `process.env.KEY`, `process.env['KEY']`, `import.meta.env.KEY`; a fallback after
//     `??` or `||`, a comparison after `===`, `!==`, `==` or `!=`; an assignment sets it.
//   - Go: `os.Getenv("KEY")`, `os.LookupEnv("KEY")`, compared with `==` or `!=`; `os.Setenv` sets it.
//   - Python: `os.environ["KEY"]`, `os.environ.get("KEY", default)`, `os.getenv("KEY", default)`; an assignment or
//     `os.environ.setdefault` sets it.
//   - Rust: `env::var("KEY")` and `env::var_os("KEY")`, with `.unwrap_or("default")`; `env::set_var` sets it.
//   - Kotlin: `System.getenv("KEY")`, with `?: "default"`.
//   - Swift: `ProcessInfo.processInfo.environment["KEY"]`, with `?? "default"`.
func envReads(tokens []token, language string) []envRead {
	var reads []envRead
	at := func(i int) string {
		if i < 0 || i >= len(tokens) {
			return ""
		}
		return tokens[i].value
	}
	literal := func(i int) (string, bool) {
		if i < 0 || i >= len(tokens) {
			return "", false
		}
		return stringValue(tokens[i], language)
	}
	// after reads what follows the read that ends at end: a fallback, a comparison, an assignment.
	after := func(read envRead, end int, fallbacks ...string) envRead {
		next := at(end + 1)
		for _, op := range fallbacks {
			if next == op {
				if value, ok := literal(end + 2); ok {
					read.fallback, read.hasFallback = value, true
				} else if at(end+2) != "" {
					read.fallback, read.hasFallback = "("+at(end+2)+")", true
				}
			}
		}
		switch next {
		case "===", "!==", "==", "!=":
			if value, ok := literal(end + 2); ok {
				read.compare = value
			}
		case "=":
			read.write = true
		}
		return read
	}
	for i, t := range tokens {
		switch language {
		case "ts":
			// process.env.KEY, process.env['KEY'], import.meta.env.KEY
			if t.value != "env" || at(i-1) != "." || (at(i-2) != "process" && !(at(i-2) == "meta" && at(i-4) == "import")) {
				continue
			}
			read := envRead{line: t.line, column: t.col + 1}
			end := -1
			if at(i+1) == "." && i+2 < len(tokens) && tokens[i+2].kind == name {
				read.key, end = tokens[i+2].value, i+2
			} else if at(i+1) == "[" && at(i+3) == "]" {
				if key, ok := literal(i + 2); ok {
					read.key, read.at, end = key, i+2, i+3
				}
			}
			if end < 0 {
				continue
			}
			reads = append(reads, after(read, end, "??", "||"))
		case "go":
			if at(i-1) != "." || at(i-2) != "os" || at(i+1) != "(" || at(i+3) != ")" {
				continue
			}
			key, ok := literal(i + 2)
			if !ok {
				continue
			}
			switch t.value {
			case "Getenv", "LookupEnv":
				reads = append(reads, after(envRead{key: key, at: i + 2, line: t.line, column: t.col + 1}, i+3))
			case "Setenv":
				reads = append(reads, envRead{key: key, at: i + 2, write: true, line: t.line, column: t.col + 1})
			}
		case "python":
			switch {
			case t.value == "environ" && at(i-1) == "." && at(i-2) == "os" && at(i+1) == "[" && at(i+3) == "]":
				if key, ok := literal(i + 2); ok {
					reads = append(reads, after(envRead{key: key, at: i + 2, line: t.line, column: t.col + 1}, i+3))
				}
			case (t.value == "get" && at(i-2) == "environ" || t.value == "getenv" && at(i-2) == "os" ||
				t.value == "setdefault" && at(i-2) == "environ") && at(i-1) == "." && at(i+1) == "(":
				key, ok := literal(i + 2)
				if !ok {
					continue
				}
				read := envRead{key: key, at: i + 2, line: t.line, column: t.col + 1, write: t.value == "setdefault"}
				if at(i+3) == "," {
					if value, ok := literal(i + 4); ok {
						read.fallback, read.hasFallback = value, true
					}
				}
				reads = append(reads, read)
			}
		case "rust":
			if at(i-1) != "::" || at(i-2) != "env" || at(i+1) != "(" || at(i+3) != ")" {
				continue
			}
			key, ok := literal(i + 2)
			if !ok {
				continue
			}
			switch t.value {
			case "var", "var_os":
				read := envRead{key: key, at: i + 2, line: t.line, column: t.col + 1}
				// .unwrap_or("default"), .unwrap_or_else(|_| "default".into())
				if at(i+4) == "." && (at(i+5) == "unwrap_or" || at(i+5) == "unwrap_or_else") && at(i+6) == "(" {
					for j := i + 7; j < len(tokens) && j < i+14 && at(j) != ")"; j++ {
						if value, ok := literal(j); ok {
							read.fallback, read.hasFallback = value, true
							break
						}
					}
				}
				reads = append(reads, read)
			case "set_var":
				reads = append(reads, envRead{key: key, at: i + 2, write: true, line: t.line, column: t.col + 1})
			}
		case "kotlin":
			if t.value != "getenv" || at(i-1) != "." || at(i-2) != "System" || at(i+1) != "(" || at(i+3) != ")" {
				continue
			}
			if key, ok := literal(i + 2); ok {
				read := envRead{key: key, at: i + 2, line: t.line, column: t.col + 1}
				// `?:` is two tokens to the lexer.
				if at(i+4) == "?" && at(i+5) == ":" {
					if value, ok := literal(i + 6); ok {
						read.fallback, read.hasFallback = value, true
					}
				}
				reads = append(reads, after(read, i+3))
			}
		case "csharp":
			if t.value != "GetEnvironmentVariable" && t.value != "SetEnvironmentVariable" || at(i-1) != "." ||
				at(i-2) != "Environment" || at(i+1) != "(" {
				continue
			}
			key, ok := literal(i + 2)
			if !ok {
				continue
			}
			if t.value == "SetEnvironmentVariable" {
				reads = append(reads, envRead{key: key, at: i + 2, write: true, line: t.line, column: t.col + 1})
				continue
			}
			if at(i+3) == ")" {
				reads = append(reads, after(envRead{key: key, at: i + 2, line: t.line, column: t.col + 1}, i+3, "??"))
			}
		case "swift":
			if t.value != "environment" || at(i-1) != "." || at(i-2) != "processInfo" || at(i+1) != "[" || at(i+3) != "]" {
				continue
			}
			if key, ok := literal(i + 2); ok {
				reads = append(reads, after(envRead{key: key, at: i + 2, line: t.line, column: t.col + 1}, i+3, "??"))
			}
		}
	}
	return reads
}
