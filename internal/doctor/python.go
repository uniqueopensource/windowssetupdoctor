package doctor

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// PATH orders the folders. Within one folder, consider only the supported
// Python filenames, in PATHEXT order. Never use an arbitrary suffix as a path.
func pythonVariants(pathExt string) []string {
	if pathExt == "" {
		pathExt = ".EXE;.BAT;.CMD"
	}
	var names []string
	for _, part := range strings.Split(pathExt, ";") {
		ext := strings.ToLower(strings.TrimSpace(part))
		switch ext {
		case ".exe", ".bat", ".cmd":
			if !slices.Contains(names, "python"+ext) {
				names = append(names, "python"+ext)
			}
		}
	}
	return names
}

// CPython's PCbuild/python.props encodes the third Windows file-version
// component as 1000*micro + 10*releaseLevel + serial. A final release ends
// in 150. The fourth component is the Python API version, not a patch number.
func pythonRelease(raw string) (release, bool) {
	parts := strings.Split(raw, ".")
	if len(parts) != 4 {
		return release{}, false
	}
	var fields [4]int
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return release{}, false
		}
		fields[i] = int(n)
	}
	if fields[0] == 0 || fields[2]%1000 != 150 || fields[3] == 0 {
		return release{}, false
	}
	return release{fields[0], fields[1], fields[2] / 1000}, true
}

// The presence of a regular uv.lock is enough. Lockfiles can exceed the
// config read limit, and their contents cannot identify an installed Python.
func isUVProject(root string) bool {
	info, err := os.Lstat(filepath.Join(root, "uv.lock"))
	return err == nil && info.Mode().IsRegular()
}

func uvPythonDetail(root string, python Tool) string {
	detail := "uv can select a Python it manages outside PATH to meet the project's version requirements."
	if python.Path != "" {
		return detail + " This scan checks the Python on PATH."
	}
	detail = "No Python was found on this process's PATH. " + detail
	if data, err := readConfig(root, ".python-version"); err == nil {
		pin := strings.TrimSpace(string(data))
		if _, n, ok := parseVersion(pin, true); ok && n > 0 && !strings.ContainsAny(pin, "vxX*") {
			detail += " .python-version requests " + pin + "."
		}
	}
	if spec, ok := readPythonRequirement(root); ok && spec != "" {
		if _, known := requiresPythonMatches(release{}, spec); known {
			detail += " pyproject.toml requires Python " + shortText(spec) + "."
		}
	}
	return detail
}

func checkPythonPin(root string, python Tool, add func(string, string, string, string, string)) {
	data, err := readConfig(root, ".python-version")
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	pin := strings.TrimSpace(string(data))
	want, n, ok := parseVersion(pin, true)
	have, known := pythonRelease(python.Version)
	if err != nil || !ok || n == 0 || !known || python.Evidence != "windows-file-version" {
		add("PYTHON_PIN_UNVERIFIED", "info", "The Python pin could not be verified",
			"Comparing .python-version requires a numeric pin and a recognizable Python file version.",
			"Check the project's pin and the interpreter selected by your Python manager.")
		return
	}
	if !slices.Equal(want[:n], have[:n]) {
		add("PYTHON_PIN_MISMATCH", "warning", "Python does not match .python-version",
			".python-version requests "+pin+", but PATH selects Python "+have.String()+".",
			"Select the intended Python environment and rescan in a fresh terminal.")
	}
}
