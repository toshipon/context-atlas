// Package cli is the `atlas` command line: the commands, the configuration file, and which
// domains and languages are wired in.
package cli

import (
	"maps"
	"strings"
)

// option describes one option of a command.
type option struct {
	// True for an option that takes a value; false for a flag.
	takesValue bool
	// True when the option may be given more than once.
	multiple bool
	// A one-letter alias; empty when there is none.
	short string
}

// parsed is what the arguments of a command line say.
type parsed struct {
	flags       map[string]bool
	values      map[string]string
	lists       map[string][]string
	positionals []string
}

// with is the same arguments with one more flag given.
func (p *parsed) with(flag string) *parsed {
	copied := *p
	copied.flags = maps.Clone(p.flags)
	if copied.flags == nil {
		copied.flags = map[string]bool{}
	}
	copied.flags[flag] = true
	return &copied
}

func (p *parsed) value(name string) (string, bool) {
	value, ok := p.values[name]
	return value, ok
}

// parseArguments reads a command line by the rules of the reference implementation's parser
// (Node's util.parseArgs in strict mode, with positionals allowed), and words its errors as
// that parser does: they are printed.
func parseArguments(args []string, options map[string]option) (*parsed, string) {
	out := &parsed{flags: map[string]bool{}, values: map[string]string{}, lists: map[string][]string{}}
	unknown := func(raw string) string {
		return "Unknown option '" + raw + "'. To specify a positional argument starting with a '-', place it at the end of the command after '--', as in '-- \"" + raw + "\""
	}
	shortAndLong := func(name string) string {
		if short := options[name].short; short != "" {
			return "-" + short + ", --" + name
		}
		return "--" + name
	}
	longOf := func(short string) (string, bool) {
		for name, spec := range options {
			if spec.short == short {
				return name, true
			}
		}
		return "", false
	}
	// set records an option. value is nil for an option given without one.
	set := func(name, raw string, value *string, inline bool) string {
		spec, known := options[name]
		if !known {
			return unknown(raw)
		}
		if spec.takesValue && value == nil {
			return "Option '" + shortAndLong(name) + " <value>' argument missing"
		}
		if !spec.takesValue && value != nil {
			return "Option '" + shortAndLong(name) + "' does not take an argument"
		}
		if spec.takesValue && !inline && len(*value) > 1 && (*value)[0] == '-' {
			return "Option '" + raw + "' argument is ambiguous.\nDid you forget to specify the option argument for '" + raw + "'?\nTo specify an option argument starting with a dash use '" + raw + "=-XYZ'."
		}
		switch {
		case !spec.takesValue:
			out.flags[name] = true
		case spec.multiple:
			out.lists[name] = append(out.lists[name], *value)
		default:
			out.values[name] = *value
		}
		return ""
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		next := func() *string {
			if i+1 < len(args) {
				i++
				return &args[i]
			}
			return nil
		}
		switch {
		case arg == "--":
			out.positionals = append(out.positionals, args[i+1:]...)
			return out, ""
		case strings.HasPrefix(arg, "--") && len(arg) > 2:
			name, inlineValue, inline := strings.Cut(arg[2:], "=")
			var value *string
			if inline {
				value = &inlineValue
			} else if options[name].takesValue {
				value = next()
			}
			if message := set(name, "--"+name, value, inline); message != "" {
				return nil, message
			}
		case strings.HasPrefix(arg, "-") && len(arg) > 1:
			// One letter, or a group of them: every letter but the last is a flag.
			letters := []rune(arg[1:])
			for position, letter := range letters {
				short := string(letter)
				name, known := longOf(short)
				if !known {
					return nil, unknown("-" + short)
				}
				var value *string
				inline := false
				if options[name].takesValue {
					if position < len(letters)-1 {
						rest := string(letters[position+1:])
						value, inline = &rest, true
					} else {
						value = next()
					}
				}
				if message := set(name, "-"+short, value, inline); message != "" {
					return nil, message
				}
				if options[name].takesValue {
					break
				}
			}
		default:
			out.positionals = append(out.positionals, arg)
		}
	}
	return out, ""
}
