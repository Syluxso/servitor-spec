// Command servitor runs the Servitor front gate or back gate on files.
//
// Usage:
//
//	servitor check-envelope <envelope.json> --payload-schema <file>
//	servitor check-result <result.json> --tool <file> [--tool <file> ...]
//
// It exits 0 when the gate accepts the input and 1 when the gate rejects
// it. On a rejection it prints the rejection Result (SPEC section 6) as
// JSON on stdout. It exits 2 on a usage error or on a file it cannot read
// or load.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	spec "github.com/Syluxso/servitor-spec"
)

const usage = `usage:
  servitor check-envelope <envelope.json> --payload-schema <file>
  servitor check-result <result.json> --tool <file> [--tool <file> ...]
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "check-envelope":
		return checkEnvelope(args[1:], stdout, stderr)
	case "check-result":
		return checkResult(args[1:], stdout, stderr)
	case "-h", "-help", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	}
	fmt.Fprintf(stderr, "servitor: unknown command %q\n%s", args[0], usage)
	return 2
}

func checkEnvelope(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("check-envelope", flag.ContinueOnError)
	flags.SetOutput(stderr)
	payloadSchema := flags.String("payload-schema", "", "the schema registered for the envelope's intent")
	files, code := parse(flags, args)
	if code >= 0 {
		return code
	}
	if len(files) != 1 || *payloadSchema == "" {
		fmt.Fprint(stderr, usage)
		return 2
	}
	input, err := os.ReadFile(files[0])
	if err != nil {
		return fail(stderr, err)
	}
	schema, err := os.ReadFile(*payloadSchema)
	if err != nil {
		return fail(stderr, err)
	}
	rejection, err := spec.CheckEnvelope(input, schema)
	return report(rejection, err, stdout, stderr)
}

func checkResult(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("check-result", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var toolFiles fileList
	flags.Var(&toolFiles, "tool", "a Tool Definition file; give one for each loaded tool")
	files, code := parse(flags, args)
	if code >= 0 {
		return code
	}
	if len(files) != 1 || len(toolFiles) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	output, err := os.ReadFile(files[0])
	if err != nil {
		return fail(stderr, err)
	}
	tools := make([][]byte, 0, len(toolFiles))
	for _, name := range toolFiles {
		body, err := os.ReadFile(name)
		if err != nil {
			return fail(stderr, err)
		}
		tools = append(tools, body)
	}
	rejection, err := spec.CheckResult(output, tools...)
	return report(rejection, err, stdout, stderr)
}

// parse reads flags before and after the file names. It returns the
// file names, and an exit code of 0 or more when the command must stop.
func parse(flags *flag.FlagSet, args []string) ([]string, int) {
	var files []string
	for {
		if err := flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, 0
			}
			return nil, 2
		}
		args = flags.Args()
		if len(args) == 0 {
			return files, -1
		}
		files = append(files, args[0])
		args = args[1:]
	}
}

func report(rejection *spec.Rejection, err error, stdout, stderr io.Writer) int {
	if err != nil {
		return fail(stderr, err)
	}
	if rejection == nil {
		return 0
	}
	body, err := json.MarshalIndent(rejection, "", "  ")
	if err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "%s\n", body)
	return 1
}

func fail(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "servitor: %s\n", err)
	return 2
}

// fileList is a flag that may be given more than once.
type fileList []string

func (f *fileList) String() string {
	return strings.Join(*f, ",")
}

func (f *fileList) Set(value string) error {
	*f = append(*f, value)
	return nil
}
