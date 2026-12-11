// Package ui provides styled terminal output for the CLI.
package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

// Terminal provides structured output with optional color and formatting.
type Terminal struct {
	out   io.Writer
	isTTY bool
}

// style is an SGR escape sequence (bold foreground color, except dim).
type style string

const (
	successColor style = "1;32"
	errorColor   style = "1;31"
	warningColor style = "1;33"
	infoColor    style = "1;36"
	headerColor  style = "1;35"
	accentColor  style = "1;34"
	dimColor     style = "90"
)

func (s style) Sprint(text string) string {
	if _, noColor := os.LookupEnv("NO_COLOR"); noColor || os.Getenv("TERM") == "dumb" {
		return text
	}
	return "\x1b[" + string(s) + "m" + text + "\x1b[0m"
}

func (s style) Fprintln(w io.Writer, text string) {
	_, _ = fmt.Fprintln(w, s.Sprint(text))
}

func (s style) Fprintf(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprint(w, s.Sprint(fmt.Sprintf(format, args...)))
}

// NewTerminal creates a terminal linked to stdout.
func NewTerminal() *Terminal {
	isTTY := term.IsTerminal(int(os.Stdout.Fd()))
	return &Terminal{out: os.Stdout, isTTY: isTTY}
}

// Banner prints a prominent header.
func (t *Terminal) Banner(title string) {
	if !t.isTTY {
		_, _ = fmt.Fprintf(t.out, "%s\n", title)
		return
	}
	width := 60
	gap := width - utf8.RuneCountInString(title) - 4
	if gap < 0 {
		gap = 0
	}
	left := gap / 2
	right := gap - left
	headerColor.Fprintln(t.out, strings.Repeat("═", width))
	headerColor.Fprintf(t.out, "║%s %s %s║\n",
		strings.Repeat(" ", left), title, strings.Repeat(" ", right))
	headerColor.Fprintln(t.out, strings.Repeat("═", width))
	_, _ = fmt.Fprintln(t.out)
}

// Section prints a secondary header.
func (t *Terminal) Section(title string) {
	if t.isTTY {
		accentColor.Fprintf(t.out, "\n▶ %s\n", title)
		dimColor.Fprintln(t.out, strings.Repeat("─", utf8.RuneCountInString(title)+2))
	} else {
		_, _ = fmt.Fprintf(t.out, "\n== %s ==\n", title)
	}
}

// Success prints a success message.
func (t *Terminal) Success(message string) { t.printMsg(successColor, "SUCCESS", message) }

// Successf prints a formatted success message.
func (t *Terminal) Successf(format string, args ...any) {
	t.Success(fmt.Sprintf(format, args...))
}

// Error prints an error message.
func (t *Terminal) Error(message string) { t.printMsg(errorColor, "ERROR", message) }

// Errorf prints a formatted error message.
func (t *Terminal) Errorf(format string, args ...any) {
	t.Error(fmt.Sprintf(format, args...))
}

// Warning prints a warning message.
func (t *Terminal) Warning(message string) { t.printMsg(warningColor, "WARNING", message) }

// Warningf prints a formatted warning message.
func (t *Terminal) Warningf(format string, args ...any) {
	t.Warning(fmt.Sprintf(format, args...))
}

// Info prints an info message.
func (t *Terminal) Info(message string) { t.printMsg(infoColor, "INFO", message) }

func (t *Terminal) printMsg(c style, label, msg string) {
	if t.isTTY {
		c.Fprintln(t.out, msg)
	} else {
		_, _ = fmt.Fprintf(t.out, "%s: %s\n", label, msg)
	}
}

// Printf writes formatted output.
func (t *Terminal) Printf(format string, args ...any) {
	_, _ = fmt.Fprintf(t.out, format, args...)
}

// Println writes a line of output.
func (t *Terminal) Println(args ...any) {
	_, _ = fmt.Fprintln(t.out, args...)
}

// SuccessSprint returns text with success color applied.
func (t *Terminal) SuccessSprint(text string) string { return t.sprintWithColor(text, successColor) }

// ErrorSprint returns text with error color applied.
func (t *Terminal) ErrorSprint(text string) string { return t.sprintWithColor(text, errorColor) }

// WarningSprint returns text with warning color applied.
func (t *Terminal) WarningSprint(text string) string { return t.sprintWithColor(text, warningColor) }

// DimSprint returns text with dim color applied.
func (t *Terminal) DimSprint(text string) string { return t.sprintWithColor(text, dimColor) }

func (t *Terminal) sprintWithColor(text string, c style) string {
	if t.isTTY {
		return c.Sprint(text)
	}
	return text
}
