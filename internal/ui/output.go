package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
)

var quiet bool

func SetQuiet(q bool) { quiet = q }

func IsTerminal() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}

func IsInteractive() bool {
	return term.IsTerminal(int(os.Stdin.Fd())) && IsTerminal()
}

func IsJSONOutput() bool {
	return outputFormat == FormatJSON
}

func HumanOutput() io.Writer {
	if IsJSONOutput() {
		return os.Stderr
	}
	return os.Stdout
}

func PrintJSONLine(data any) {
	_ = json.NewEncoder(os.Stdout).Encode(data)
}

func PrintJSON(data any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(data)
}

func PrintJSONRaw(data json.RawMessage) {
	var buf bytes.Buffer
	if json.Indent(&buf, data, "", "  ") == nil {
		fmt.Println(buf.String())
	} else {
		fmt.Println(string(data))
	}
}

func PrintSuccess(message string) {
	if quiet {
		return
	}
	fmt.Fprintf(HumanOutput(), "\n  %s %s\n\n", Success.Render("✓"), message)
}

func PrintError(err error) {
	fmt.Fprintf(os.Stderr, "\n  %s %s\n\n", Error.Render("✗"), err.Error())
}

func PrintWarning(message string) {
	if quiet {
		return
	}
	fmt.Fprintf(HumanOutput(), "  %s %s\n", Warning.Render("!"), message)
}

func PrintWarningToStderr(message string) {
	fmt.Fprintf(os.Stderr, "  %s %s\n", Warning.Render("!"), message)
}

func PrintInfo(message string) {
	if quiet {
		return
	}
	fmt.Fprintf(HumanOutput(), "  %s %s\n", Info.Render("i"), message)
}
