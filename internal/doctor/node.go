package doctor

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type release [3]int

func (v release) String() string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }
func cmp(a, b release) int {
	for i := range a {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

func parseVersion(s string, partial bool) (release, int, bool) {
	var r release
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	parts := strings.Split(s, ".")
	if len(parts) > 3 || !partial && len(parts) != 3 {
		return r, 0, false
	}
	for i, p := range parts {
		if partial && (p == "*" || strings.EqualFold(p, "x")) {
			for _, more := range parts[i+1:] {
				if more != "*" && !strings.EqualFold(more, "x") {
					return r, 0, false
				}
			}
			return r, i, true
		}
		if p == "" || len(p) > 7 || len(p) > 1 && p[0] == '0' {
			return r, 0, false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return r, 0, false
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return r, 0, false
		}
		r[i] = n
	}
	return r, len(parts), true
}

func bump(v release, index int) release {
	v[index]++
	for i := index + 1; i < len(v); i++ {
		v[i] = 0
	}
	return v
}

func compareToken(installed release, op, word string) (match bool, known bool) {
	v, n, ok := parseVersion(word, true)
	if !ok {
		return false, false
	}
	if n == 0 {
		if op == "" || op == "=" {
			return true, true
		}
		return false, false
	}
	d := cmp(installed, v)
	switch op {
	case "", "=":
		if n == 3 {
			return d == 0, true
		}
		return d >= 0 && cmp(installed, bump(v, n-1)) < 0, true
	case ">=":
		return d >= 0, true
	case "<":
		return d < 0, true
	case ">":
		if n < 3 {
			return cmp(installed, bump(v, n-1)) >= 0, true
		}
		return d > 0, true
	case "<=":
		if n < 3 {
			return cmp(installed, bump(v, n-1)) < 0, true
		}
		return d <= 0, true
	case "^":
		i := 0
		for i < n-1 && v[i] == 0 {
			i++
		}
		return d >= 0 && cmp(installed, bump(v, i)) < 0, true
	case "~":
		i := 0
		if n >= 2 {
			i = 1
		}
		return d >= 0 && cmp(installed, bump(v, i)) < 0, true
	}
	return false, false
}

func satisfies(installed release, spec string) (match, known bool) {
	allKnown := true
	for _, branch := range strings.Split(spec, "||") {
		words := strings.Fields(branch)
		if len(words) == 0 {
			return false, false
		}
		if len(words) == 3 && words[1] == "-" {
			low, _, lowOK := parseVersion(words[0], true)
			high, n, highOK := parseVersion(words[2], true)
			if !lowOK || !highOK {
				allKnown = false
				continue
			}
			// The lower bound is zero-filled. Compare only the supplied upper
			// components so "18 - 20.10" includes every 20.10.x release.
			if cmp(installed, low) >= 0 && slices.Compare(installed[:n], high[:n]) <= 0 {
				return true, true
			}
			continue
		}
		branchMatch, branchKnown := true, true
		for i := 0; i < len(words); i++ {
			word, op := words[i], ""
			for _, candidate := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
				if strings.HasPrefix(word, candidate) {
					op = candidate
					word = strings.TrimPrefix(word, candidate)
					break
				}
			}
			if word == "" && op != "" && i+1 < len(words) {
				i++
				word = words[i]
			}
			match, known := compareToken(installed, op, word)
			branchMatch = branchMatch && match
			branchKnown = branchKnown && known
		}
		if branchMatch && branchKnown {
			return true, true
		}
		allKnown = allKnown && branchKnown
	}
	return false, allKnown
}

func pinsConflict(a, b string) bool {
	first, n, ok := parseVersion(a, true)
	second, m, ok2 := parseVersion(b, true)
	// A partial pin such as 20.11 agrees with any 20.11.x release.
	shared := min(n, m)
	return ok && ok2 && !slices.Equal(first[:shared], second[:shared])
}

// Named Node release lines from https://github.com/nodejs/Release/blob/main/schedule.json.
// These are major versions, not exact patch versions or a list of supported releases.
const nodeLTSTableDate = "2027-01-01"

var nodeLTSMajors = map[string]string{
	"argon": "4", "boron": "6", "carbon": "8", "dubnium": "10",
	"erbium": "12", "fermium": "14", "gallium": "16", "hydrogen": "18",
	"iron": "20", "jod": "22", "krypton": "24", "lithium": "26",
}

// resolveNVMRCPin explains an LTS selector and returns only what can be compared offline.
func resolveNVMRCPin(raw string, add func(string, string, string, string, string)) string {
	name, isLTS := strings.CutPrefix(raw, "lts/")
	if !isLTS {
		return raw
	}
	const snapshot = " The built-in LTS table (" + nodeLTSTableDate + ") may be out of date."
	const next = "Use your trusted Node version manager to confirm the exact release."
	if name == "*" {
		add("NODE_LTS_ALIAS", "info", "The project uses a Node LTS alias",
			".nvmrc: lts/* selects the latest long-term support release, not a fixed version. It is not compared offline."+snapshot, next)
		return ""
	}
	if major, known := nodeLTSMajors[name]; known {
		add("NODE_LTS_ALIAS", "info", "The project uses a Node LTS alias",
			".nvmrc: "+raw+" means Node "+major+".x; only the major version is compared."+snapshot, next)
		return major
	}
	add("NODE_PIN_UNSUPPORTED", "info", "The Node LTS name is unknown",
		"The .nvmrc LTS name is not in this offline snapshot."+snapshot, next)
	return ""
}

func checkNodeVersions(project ProjectNode, node Tool, add func(string, string, string, string, string)) {
	pins := []struct{ file, raw, version string }{
		{".nvmrc", project.NVMRC, resolveNVMRCPin(project.NVMRC, add)},
		{".node-version", project.NodeVersion, project.NodeVersion},
		{"package.json volta.node", project.VoltaNode, project.VoltaNode},
	}
	for i, pin := range pins {
		for _, other := range pins[i+1:] {
			if pinsConflict(pin.version, other.version) {
				add("NODE_PINS_CONFLICT", "warning", "Project files declare different Node versions",
					pin.file+": "+pin.raw+"; "+other.file+": "+other.raw+".",
					"Align those files with the Node version the project is intended to use.")
			}
		}
	}
	if volta, _, ok := parseVersion(project.VoltaNode, false); ok && project.Engines != "" {
		if match, known := satisfies(volta, project.Engines); known && !match {
			add("NODE_PINS_CONFLICT", "warning", "The Volta pin is outside the project's Node range",
				"package.json volta.node: "+project.VoltaNode+"; engines.node: "+project.Engines+".",
				"Align volta.node with the supported engines.node range in package.json.")
		}
	}
	if node.Path == "" {
		return
	}
	v, _, versionOK := parseVersion(node.Version, false)
	if project.Engines == "" && project.NVMRC == "" && project.NodeVersion == "" && project.VoltaNode == "" {
		return
	}
	if !versionOK {
		add("NODE_VERSION_UNVERIFIED", "info", "The Node version could not be verified",
			"An executable was found, but it did not expose a supported file version. It was not run.",
			"Confirm the Node version manually using an executable you trust, then compare it with the project files.")
		return
	}
	if project.Engines != "" {
		match, known := satisfies(v, project.Engines)
		switch {
		case !known:
			add("NODE_RANGE_UNSUPPORTED", "info", "The Node range could not be checked",
				"package.json engines.node uses syntax outside the supported stable-version range checks.",
				"Compare your trusted Node version with the project's complete version range.")
		case !match:
			add("NODE_ENGINE_MISMATCH", "warning", "Node does not match the project's declared engine range",
				"Node file version: "+v.String()+"; package.json engines.node: "+project.Engines+".",
				"Select a Node version that satisfies engines.node and rerun the check in a new terminal.")
		}
	}
	for _, pin := range pins {
		if pin.version == "" {
			continue
		}
		_, n, ok := parseVersion(pin.version, true)
		matches, _ := compareToken(v, "=", pin.version)
		if !ok || n == 0 {
			add("NODE_PIN_UNSUPPORTED", "info", "A Node pin was not resolved to a stable release",
				pin.file+" uses syntax or an alias that this offline check does not resolve.",
				"Use your trusted Node manager to resolve that pin if you need to compare its exact release.")
		} else if !matches {
			add("NODE_PIN_MISMATCH", "warning", "Node does not match a project version pin",
				"Node file version: "+v.String()+"; "+pin.file+": "+pin.raw+".",
				"Select the intended project Node version, then reopen the terminal and run this check again.")
		}
	}
}
