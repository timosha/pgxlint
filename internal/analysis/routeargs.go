package analysis

import "strings"

// valueFlagKinds lists the configuration flags that consume a value
// (registered with FlagSet.Func by RegisterFlags); every other
// configuration flag is boolean. Keep in sync with RegisterFlags — the
// TestRouteArgsKnowsRegisteredFlags test enforces it.
var valueFlagNames = map[string]bool{
	"conn-allowlist":          true,
	"external-call-packages": true,
	"phases":                 true,
}

// RouteArgs splits command-line arguments into pgxlint configuration
// arguments and go/analysis driver arguments. It mirrors the flag
// package's scanning rules: parsing stops at the first non-flag argument
// or at a bare "--"; boolean flags never consume the following token,
// value flags take either the "-name=value" or the "-name value" form.
func RouteArgs(args []string) (cfgArgs, driverArgs []string) {
	cfgFlags := make(map[string]bool, len(allRules)+1)
	for _, r := range allRules {
		cfgFlags[r.ID] = true
	}
	cfgFlags["skip-tests"] = true
	for name := range valueFlagNames {
		cfgFlags[name] = true
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			return cfgArgs, append(driverArgs, args[i:]...)
		}
		body := strings.TrimLeft(arg, "-")
		if body == "" {
			return cfgArgs, append(driverArgs, args[i:]...)
		}
		name := body
		inline := false
		if eq := strings.Index(body, "="); eq >= 0 {
			name, inline = body[:eq], true
		}
		if !cfgFlags[name] {
			driverArgs = append(driverArgs, arg)
			continue
		}
		if valueFlagNames[name] && !inline {
			if i+1 < len(args) {
				cfgArgs = append(cfgArgs, arg, args[i+1])
				i++
				continue
			}
		}
		cfgArgs = append(cfgArgs, arg)
	}
	return cfgArgs, driverArgs
}
