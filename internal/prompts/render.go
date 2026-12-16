package prompts

import "regexp"

var varBraceRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

func SafeSubstitute(tmpl string, vars map[string]string) string {
	return varBraceRe.ReplaceAllStringFunc(tmpl, func(match string) string {
		key := match[2 : len(match)-1]
		if v, ok := vars[key]; ok {
			return v
		}
		return match
	})
}

func Render(name string, vars map[string]string) string {
	t, ok := TemplatesEN[name]
	if !ok {
		return ""
	}
	return SafeSubstitute(t, vars)
}

var TemplatesEN = map[string]string{}
