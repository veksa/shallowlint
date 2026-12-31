package main

import (
	"fmt"
	"strings"

	"github.com/veksa/shallowlint/internal/jsjson"
)

// optionSpec is one option: its long name, its one-letter name, and whether it takes a value.
type optionSpec struct {
	long   string
	short  byte
	string bool
}

var optionSpecs = []optionSpec{
	{long: "json"}, {long: "format", string: true}, {long: "all"}, {long: "baseline", string: true},
	{long: "update-baseline"}, {long: "shrink"}, {long: "base", string: true}, {long: "at", string: true}, {long: "config", string: true},
	{long: "no-cache"}, {long: "claude"}, {long: "codex"},
	{long: "help", short: 'h'}, {long: "version", short: 'v'},
}

type parsedArgs struct {
	flags       map[string]bool
	strings     map[string]string
	positionals []string
}

func (p parsedArgs) text(name string) *string {
	if value, ok := p.strings[name]; ok {
		return &value
	}
	return nil
}

func byLong(name string) *optionSpec {
	for i := range optionSpecs {
		if optionSpecs[i].long == name {
			return &optionSpecs[i]
		}
	}
	return nil
}

func byShort(c byte) *optionSpec {
	for i := range optionSpecs {
		if optionSpecs[i].short == c {
			return &optionSpecs[i]
		}
	}
	return nil
}

func unknownOption(option string) error {
	return fmt.Errorf("Unknown option '%s'. To specify a positional argument starting with a '-', place it at the end "+
		"of the command after '--', as in '-- %s", option, quote(option))
}

func (o *optionSpec) shortAndLong() string {
	if o.short != 0 {
		return "-" + string(o.short) + ", --" + o.long
	}
	return "--" + o.long
}

type token struct {
	spec     *optionSpec
	raw      string
	value    *string
	inline   bool
	consumed bool
}

// parseArgs reads the options strictly, with positionals allowed: an unknown option, a missing value or a value given
// to a flag is an error, worded as Node's util.parseArgs words it.
func parseArgs(argv []string) (parsedArgs, error) {
	result := parsedArgs{flags: map[string]bool{}, strings: map[string]string{}}
	var tokens []token
	for index := 0; index < len(argv); index++ {
		arg := argv[index]
		next := func() *string {
			if index+1 < len(argv) {
				return &argv[index+1]
			}
			return nil
		}
		switch {
		case arg == "--":
			result.positionals = append(result.positionals, argv[index+1:]...)
			index = len(argv)
		case len(arg) == 2 && arg[0] == '-' && arg[1] != '-':
			spec := byShort(arg[1])
			t := token{spec: spec, raw: arg}
			if spec != nil && spec.string {
				if value := next(); value != nil {
					t.value, t.consumed = value, true
					index++
				}
			}
			tokens = append(tokens, t)
		case len(arg) > 2 && arg[0] == '-' && arg[1] != '-':
			// A short group: -hv. A string option inside takes the rest as its value.
			for i := 1; i < len(arg); i++ {
				spec := byShort(arg[i])
				if spec != nil && spec.string {
					if i == 1 {
						value := arg[2:]
						tokens = append(tokens, token{spec: spec, raw: "-" + string(arg[i]), value: &value, inline: true})
					} else {
						t := token{spec: spec, raw: "-" + string(arg[i])}
						if i == len(arg)-1 {
							if value := next(); value != nil {
								t.value, t.consumed = value, true
								index++
							}
						}
						tokens = append(tokens, t)
					}
					break
				}
				tokens = append(tokens, token{spec: spec, raw: "-" + string(arg[i])})
			}
		case strings.HasPrefix(arg, "--"):
			name, value, inline := strings.Cut(arg[2:], "=")
			spec := byLong(name)
			t := token{spec: spec, raw: "--" + name}
			if inline {
				t.value, t.inline = &value, true
			} else if spec != nil && spec.string {
				if v := next(); v != nil {
					t.value, t.consumed = v, true
					index++
				}
			}
			tokens = append(tokens, t)
		default:
			result.positionals = append(result.positionals, arg)
		}
	}
	for _, t := range tokens {
		if t.spec == nil {
			return result, unknownOption(t.raw)
		}
		if t.spec.string {
			if t.value == nil {
				return result, fmt.Errorf("Option '%s <value>' argument missing", t.spec.shortAndLong())
			}
			if t.consumed && strings.HasPrefix(*t.value, "-") {
				example := "--" + t.spec.long + "=-XYZ"
				if !strings.HasPrefix(t.raw, "--") {
					example = t.raw + "-XYZ"
				}
				return result, fmt.Errorf("Option '%s' argument is ambiguous.\nDid you forget to specify the option "+
					"argument for '%s'?\nTo specify an option argument starting with a dash use '%s'.", t.raw, t.raw, example)
			}
			result.strings[t.spec.long] = *t.value
		} else {
			if t.value != nil {
				return result, fmt.Errorf("Option '%s' does not take an argument", t.spec.shortAndLong())
			}
			result.flags[t.spec.long] = true
		}
	}
	return result, nil
}

func quote(text string) string {
	out, _ := jsjson.Marshal(text)
	return string(out)
}
