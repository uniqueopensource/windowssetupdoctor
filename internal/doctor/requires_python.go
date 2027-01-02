package doctor

import (
	"errors"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
)

// Only compare stable numeric releases. PEP 440 supports other forms (such
// as epochs, pre-releases and arbitrary equality) that cannot be verified
// from our conservative Windows file-version evidence.
func requiresPythonMatches(have release, spec string) (match, known bool) {
	if strings.TrimSpace(spec) == "" {
		return true, true
	}
	match = true
	for _, clause := range strings.Split(spec, ",") {
		clause = strings.TrimSpace(clause)
		var op string
		for _, candidate := range []string{">=", "<=", "==", "!=", "~=", ">", "<"} {
			if strings.HasPrefix(clause, candidate) {
				op = candidate
				break
			}
		}
		if op == "" {
			return false, false
		}
		word := strings.TrimSpace(strings.TrimPrefix(clause, op))
		wildcard := strings.HasSuffix(word, ".*")
		if wildcard {
			if op != "==" && op != "!=" {
				return false, false
			}
			word = strings.TrimSuffix(word, ".*")
		}
		for _, c := range word {
			if !(c >= '0' && c <= '9' || c == '.') {
				return false, false
			}
		}
		want, n, ok := parseVersion(word, true)
		if !ok || n == 0 || wildcard && n == 3 {
			return false, false
		}
		d := cmp(have, want)
		same := d == 0
		if wildcard {
			same = d >= 0 && cmp(have, bump(want, n-1)) < 0
		}
		var meets bool
		switch op {
		case "==":
			meets = same
		case "!=":
			meets = !same
		case ">=":
			meets = d >= 0
		case "<=":
			meets = d <= 0
		case ">":
			meets = d > 0
		case "<":
			meets = d < 0
		case "~=":
			if n < 2 {
				return false, false
			}
			meets = d >= 0 && cmp(have, bump(want, n-2)) < 0
		}
		match = match && meets
	}
	return match, true
}

// A deeply nested file can need gigabytes to parse. Real projects stay far
// below these limits, so check the size, dots per line and open brackets first.
func tooDeep(data []byte) bool {
	const limit = 100
	if len(data) > 256<<10 {
		return true
	}
	dots, open := 0, 0
	for _, c := range data {
		switch c {
		case '\n':
			dots = 0
		case '.':
			dots++
		case '[', '{':
			open++
		case ']', '}':
			open = max(open-1, 0)
		}
		if dots > limit || open > limit {
			return true
		}
	}
	return false
}

// An absent requirement is valid. A false result means it could not be read safely.
func readPythonRequirement(root string) (string, bool) {
	data, err := readConfig(root, "pyproject.toml")
	if errors.Is(err, os.ErrNotExist) {
		return "", true
	}
	if err != nil || tooDeep(data) {
		return "", false
	}
	var config map[string]any
	if _, err := toml.Decode(string(data), &config); err != nil {
		return "", false
	}
	project, _ := config["project"].(map[string]any)
	value, exists := project["requires-python"]
	if !exists {
		return "", true
	}
	spec, ok := value.(string)
	return strings.TrimSpace(spec), ok
}

func checkRequiresPython(root string, python Tool, add func(string, string, string, string, string)) {
	unverified := func() {
		add("PYTHON_REQUIRES_UNVERIFIED", "info", "The Python requirement could not be verified",
			"Comparing pyproject.toml requires a supported numeric requires-python specifier and recognizable Python file version.",
			"Check the project's requires-python field and the interpreter selected by your Python manager.")
	}
	spec, ok := readPythonRequirement(root)
	if !ok {
		unverified()
		return
	}
	if spec == "" {
		return
	}
	have, known := pythonRelease(python.Version)
	if !known || python.Evidence != "windows-file-version" {
		unverified()
		return
	}
	match, known := requiresPythonMatches(have, spec)
	if !known {
		unverified()
		return
	}
	if !match {
		add("PYTHON_REQUIRES_MISMATCH", "warning", "Python does not satisfy pyproject.toml",
			"requires-python requests "+shortText(spec)+", but PATH selects Python "+have.String()+".",
			"Select a compatible Python environment and rescan in a fresh terminal.")
	}
}
