package doctor

import (
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	maxBinarySize  = 200 << 20
	peMachineI386  = 0x014c
	peMachineARM   = 0x01c0
	peMachineThumb = 0x01c2
	peMachineARMNT = 0x01c4
	peMachineAMD64 = 0x8664
	peMachineARM64 = 0xaa64
	peMachineIA64  = 0x0200
	peMagic32      = 0x010b
	peMagic64      = 0x020b
)

func localBinary(path string) (string, bool) {
	canonicalPath, err := filepath.EvalSymlinks(path)
	if err != nil || !platformLocalPath(canonicalPath) {
		return "", false
	}
	fi, err := os.Stat(canonicalPath)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() <= 0 || fi.Size() > maxBinarySize {
		return "", false
	}
	return canonicalPath, true
}

// readPEBitness reports 32 or 64 from a local PE file's headers without
// loading or executing it. Unknown, non-PE or unreadable files return 0.
func readPEBitness(path string) int {
	canonicalPath, ok := localBinary(path)
	if !ok {
		return 0
	}
	f, err := os.Open(canonicalPath)
	if err != nil {
		return 0
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() <= 0 || fi.Size() > maxBinarySize {
		return 0
	}
	return peBitness(f, fi.Size())
}

func peBitness(r io.ReaderAt, size int64) int {
	if size < 64 {
		return 0
	}
	var dos [64]byte
	if n, err := r.ReadAt(dos[:], 0); n < len(dos) || (err != nil && !errors.Is(err, io.EOF)) {
		return 0
	}
	if dos[0] != 'M' || dos[1] != 'Z' {
		return 0
	}
	peOffset := int64(binary.LittleEndian.Uint32(dos[0x3c:0x40]))
	if peOffset < 4 || peOffset > size-26 {
		return 0
	}
	var hdr [26]byte
	if n, err := r.ReadAt(hdr[:], peOffset); n < len(hdr) || (err != nil && !errors.Is(err, io.EOF)) {
		return 0
	}
	if hdr[0] != 'P' || hdr[1] != 'E' || hdr[2] != 0 || hdr[3] != 0 {
		return 0
	}
	machine := binary.LittleEndian.Uint16(hdr[4:6])
	optSize := binary.LittleEndian.Uint16(hdr[20:22])
	if optSize < 2 {
		return 0
	}
	magic := binary.LittleEndian.Uint16(hdr[24:26])
	switch {
	case magic == peMagic32 && (machine == peMachineI386 || machine == peMachineARM || machine == peMachineThumb || machine == peMachineARMNT):
		return 32
	case magic == peMagic64 && (machine == peMachineAMD64 || machine == peMachineARM64 || machine == peMachineIA64):
		return 64
	default:
		return 0
	}
}

func checkPythonBitness(python Tool, bits func(string) int, add func(string, string, string, string, string)) {
	if bits == nil || bits(python.Path) != 32 {
		return
	}
	add("PYTHON_32BIT", "warning", "PATH selects a 32-bit Python",
		python.Path+` is a 32-bit executable. Large packages such as NumPy no longer provide 32-bit Windows wheels, so pip tries to build them from source and fails with errors such as "Failed building wheel" or "Microsoft Visual C++ 14.0 or greater is required".`,
		"Install 64-bit Python, recreate your virtual environment with it, and rescan in a fresh terminal.")
}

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
