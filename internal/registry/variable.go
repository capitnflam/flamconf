package registry

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Variable types.
const (
	VarString = "string"
	VarBool   = "bool"
	VarInt    = "int"
)

// EffectiveType returns the variable's type, VarString when not set (a
// variable with no type is checked as a string, but keeps the type of a
// value written in YAML).
func (v Variable) EffectiveType() string {
	if v.Type == "" {
		return VarString
	}
	return v.Type
}

// Parse converts an answer (typed, or from a YAML file) to the variable's
// type and checks it against its choices and pattern.
func (v Variable) Parse(answer any) (any, error) {
	var val any
	switch v.EffectiveType() {
	case VarBool:
		switch a := answer.(type) {
		case bool:
			val = a
		case string:
			switch strings.ToLower(strings.TrimSpace(a)) {
			case "true", "yes", "y", "on", "1":
				val = true
			case "false", "no", "n", "off", "0":
				val = false
			default:
				return nil, fmt.Errorf("%q is not yes or no", a)
			}
		default:
			return nil, fmt.Errorf("%v is not yes or no", answer)
		}
	case VarInt:
		switch a := answer.(type) {
		case int:
			val = a
		case int64:
			val = int(a)
		case uint64:
			val = int(a)
		case float64:
			if a != float64(int(a)) {
				return nil, fmt.Errorf("%v is not a whole number", a)
			}
			val = int(a)
		case string:
			n, err := strconv.Atoi(strings.TrimSpace(a))
			if err != nil {
				return nil, fmt.Errorf("%q is not a whole number", a)
			}
			val = n
		default:
			return nil, fmt.Errorf("%v is not a whole number", answer)
		}
	default:
		switch answer.(type) {
		case map[string]any, []any, nil:
			return nil, fmt.Errorf("%v is not a single value", answer)
		}
		text := fmt.Sprint(answer)
		// A variable with no type keeps a value from a YAML file as it is
		// (true stays a bool), as before types existed; type: string makes
		// it text.
		val = answer
		if v.Type == VarString {
			val = text
		}
		if v.Pattern != "" {
			re, err := regexp.Compile("^(?:" + v.Pattern + ")$")
			if err != nil {
				return nil, err
			}
			if !re.MatchString(text) {
				return nil, fmt.Errorf("%q doesn't match %s", text, v.Pattern)
			}
		}
	}
	if len(v.Choices) > 0 {
		for _, c := range v.Choices {
			if cv, err := (Variable{Type: v.Type}).Parse(c); err == nil && fmt.Sprint(cv) == fmt.Sprint(val) {
				return val, nil
			}
		}
		shown := fmt.Sprint(val)
		if _, ok := val.(string); ok {
			shown = strconv.Quote(shown)
		}
		return nil, fmt.Errorf("%s is not one of %s", shown, v.ChoiceList())
	}
	return val, nil
}

// ChoiceList returns the choices as "a, b, c".
func (v Variable) ChoiceList() string {
	s := make([]string, len(v.Choices))
	for i, c := range v.Choices {
		s[i] = fmt.Sprint(c)
	}
	return strings.Join(s, ", ")
}

// DefaultFor returns the default for goos, still a template if it holds one,
// and whether there is one.
func (v Variable) DefaultFor(goos string) (any, bool) {
	if m, ok := v.Default.(map[string]any); ok {
		d, ok := m[goos]
		return d, ok && d != nil
	}
	return v.Default, v.Default != nil
}

// IsTemplateDefault reports whether a default value is a template to fill
// in with the machine's facts.
func IsTemplateDefault(d any) bool {
	s, ok := d.(string)
	return ok && strings.Contains(s, "{{")
}

func (v Variable) validate(where string) []string {
	var p []string
	if v.Prompt == "" {
		p = append(p, where+": prompt is required")
	}
	switch v.EffectiveType() {
	case VarString, VarBool, VarInt:
	default:
		return append(p, fmt.Sprintf("%s: type %q must be string, bool or int", where, v.Type))
	}
	if v.Pattern != "" {
		if v.EffectiveType() != VarString {
			p = append(p, where+": pattern only applies to a string variable")
		} else if _, err := regexp.Compile(v.Pattern); err != nil {
			p = append(p, fmt.Sprintf("%s: pattern: %v", where, err))
		}
	}
	for i, c := range v.Choices {
		if _, err := (Variable{Type: v.Type, Pattern: v.Pattern}).Parse(c); err != nil {
			p = append(p, fmt.Sprintf("%s.choices[%d]: %v", where, i, err))
		}
	}
	defaults := map[string]any{"": v.Default}
	if m, ok := v.Default.(map[string]any); ok {
		defaults = m
		for k := range m {
			if !IsPlatform(k) {
				p = append(p, fmt.Sprintf("%s.default: unknown platform %q (expected one of %s)", where, k, strings.Join(Platforms, ", ")))
			}
		}
	}
	for _, k := range sortedNames(defaults) {
		d := defaults[k]
		if d == nil || IsTemplateDefault(d) {
			continue
		}
		if _, err := v.Parse(d); err != nil {
			w := where + ".default"
			if k != "" {
				w += "." + k
			}
			p = append(p, fmt.Sprintf("%s: %v", w, err))
		}
	}
	return p
}

func sortedNames[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
