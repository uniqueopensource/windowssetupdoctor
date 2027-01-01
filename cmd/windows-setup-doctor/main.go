package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/uniqueopensource/windowssetupdoctor/internal/doctor"
)

var version = "dev"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv, nil)) }

func run(args []string, stdout, stderr io.Writer, env func(string) string, savedPaths func() (string, string)) int {
	if len(args) > 0 {
		switch args[0] {
		case "--version", "version":
			fmt.Fprintln(stdout, "Windows Setup Doctor", version)
			return 0
		case "--help", "-h", "help":
			usage(stdout)
			return 0
		case "scan":
			args = args[1:]
		default:
			fmt.Fprintln(stderr, "Expected scan, --version, or --help.")
			return 2
		}
	}
	flags := flag.NewFlagSet("scan", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { usage(stderr); flags.PrintDefaults() }
	root := flags.String("workspace", ".", "existing workspace directory")
	format := flags.String("format", "text", "report format: text, json, or html")
	editor := flags.String("editor-python", "", "absolute path reported by the editor")
	source := flags.String("source", "current-process", "PATH source label (current-process or vscode-extension-host)")
	redact := flags.Bool("redact", false, "omit raw paths and project configuration in the report")
	fail := flags.String("fail-on", "", "exit with status 1 for findings at or above this level (info, warning, or error)")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	threshold := doctor.Severity(*fail)
	switch {
	case *format != "text" && *format != "json" && *format != "html":
		fmt.Fprintf(stderr, "Invalid --format %q. Choose text, json, or html.\n", safe(*format))
		return 2
	case *source != "current-process" && *source != "vscode-extension-host":
		fmt.Fprintf(stderr, "Invalid --source %q. Choose current-process or vscode-extension-host.\n", safe(*source))
		return 2
	case *fail != "" && threshold == 0:
		fmt.Fprintf(stderr, "Invalid --fail-on %q. Choose info, warning, or error.\n", safe(*fail))
		return 2
	case flags.NArg() != 0:
		fmt.Fprintf(stderr, "Unexpected argument %q. See --help.\n", safe(flags.Arg(0)))
		return 2
	}
	r, err := doctor.Scan(doctor.Options{Workspace: *root, EditorPython: *editor, Path: env("PATH"), PathExt: env("PATHEXT"),
		VirtualEnv: env("VIRTUAL_ENV"), CondaPrefix: env("CONDA_PREFIX"), Source: *source, SavedPaths: savedPaths})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if *redact {
		r = r.Redacted()
	}
	switch *format {
	case "json":
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r); err != nil {
			fmt.Fprintln(stderr, "Could not encode diagnostic output.")
			return 2
		}
	case "html":
		if err := htmlReport.Execute(stdout, r); err != nil {
			fmt.Fprintln(stderr, "Could not write HTML report.")
			return 2
		}
	default:
		writeText(stdout, r)
	}
	return findingsExitCode(r.Findings, threshold)
}

func findingsExitCode(findings []doctor.Finding, threshold int) int {
	if threshold == 0 {
		return 0
	}
	for _, f := range findings {
		if doctor.Severity(f.Severity) >= threshold {
			return 1
		}
	}
	return 0
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Windows Setup Doctor: read-only Python and Node setup diagnostics")
	fmt.Fprintln(w, "Usage: windowssetupdoctor scan [--workspace PATH] [--format text|json|html] [--redact]")
	fmt.Fprintln(w, "                               [--fail-on info|warning|error]")
	fmt.Fprintln(w, "       windowssetupdoctor --version")
	fmt.Fprintln(w, "Exit status: 0 report produced, 1 finding meets --fail-on, 2 usage or scan error.")
}

type requirement struct{ Label, Value string }

func nodeRequirements(node doctor.ProjectNode) []requirement {
	var present []requirement
	for _, req := range []requirement{
		{"package.json packageManager", node.PackageManager},
		{"package.json engines.node", node.Engines},
		{"package.json engines.npm", node.NPMEngines},
		{"package.json volta.node", node.VoltaNode},
		{".nvmrc", node.NVMRC},
		{".node-version", node.NodeVersion},
	} {
		if req.Value != "" {
			present = append(present, req)
		}
	}
	return present
}

func writeText(w io.Writer, r doctor.Report) {
	fmt.Fprintf(w, "Windows Setup Doctor (%s)\nWorkspace: %s\nPATH source: %s\n\n", safe(r.Platform), safe(r.Workspace), safe(r.Source))
	for _, t := range r.Tools {
		p := t.Path
		if p == "" {
			p = "not found"
		}
		if t.Version != "" {
			p += " (" + t.Version + "; " + t.Evidence + ")"
		}
		fmt.Fprintf(w, "%-14s %s\n", safe(t.Name)+":", safe(p))
	}
	if reqs := nodeRequirements(r.Node); len(reqs) != 0 {
		fmt.Fprintln(w, "\nProject Node requirements:")
		for _, req := range reqs {
			fmt.Fprintf(w, "%s: %s\n", req.Label, safe(req.Value))
		}
	}
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, "\nNo findings in the checks performed.")
		return
	}
	for _, f := range r.Findings {
		fmt.Fprintf(w, "\n[%s] %s (%s)\n%s\nNext: %s\n", strings.ToUpper(safe(f.Severity)), safe(f.Title), safe(f.Code), safe(f.Detail), safe(f.Fix))
	}
}

func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return '�'
		}
		return r
	}, s)
}
