package ui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"craftops/internal/domain"
)

// Table renders a simple aligned table.
func (t *Terminal) Table(headers []string, rows [][]string) {
	if len(headers) == 0 {
		return
	}
	// Measure every cell once; reuse the lengths for padding below.
	headerLens := make([]int, len(headers))
	widths := make([]int, len(headers))
	for i, h := range headers {
		headerLens[i] = visibleLen(h)
		widths[i] = headerLens[i]
	}
	rowLens := make([][]int, len(rows))
	for r, row := range rows {
		rowLens[r] = make([]int, len(row))
		for i, cell := range row {
			rowLens[r][i] = visibleLen(cell)
			if i < len(widths) && rowLens[r][i] > widths[i] {
				widths[i] = rowLens[r][i]
			}
		}
	}

	formatRow := func(cells []string, lens []int) string {
		var b strings.Builder
		for i, cell := range cells {
			if i > 0 {
				b.WriteString("  ")
			}
			if i < len(widths) {
				b.WriteString(pad(cell, widths[i], lens[i]))
			} else {
				b.WriteString(cell)
			}
		}
		return strings.TrimRight(b.String(), " ")
	}

	headerRow := formatRow(headers, headerLens)
	_, _ = fmt.Fprintln(t.out, headerRow)
	if t.isTTY {
		_, _ = fmt.Fprintln(t.out, strings.Repeat("─", visibleLen(headerRow)))
	}
	for r, row := range rows {
		_, _ = fmt.Fprintln(t.out, formatRow(row, rowLens[r]))
	}
}

// visibleLen returns the rune count ignoring ANSI escape sequences.
func visibleLen(s string) int {
	n := 0
	for i := 0; i < len(s); {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && s[i] != 'm' {
				i++
			}
			i++
			continue
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		n++
		i += size
	}
	return n
}

func pad(s string, w, length int) string {
	if length < w {
		return s + strings.Repeat(" ", w-length)
	}
	return s
}

// HealthCheckTable renders a diagnostic results table with colored status.
func (t *Terminal) HealthCheckTable(checks []domain.HealthCheck) {
	headers := []string{"Component", "Status", "Details"}
	rows := make([][]string, len(checks))
	for i, check := range checks {
		status := string(check.Status)
		switch check.Status {
		case domain.StatusOK:
			status = t.SuccessSprint(status)
		case domain.StatusWarn:
			status = t.WarningSprint(status)
		case domain.StatusError:
			status = t.ErrorSprint(status)
		}
		rows[i] = []string{check.Name, status, check.Message}
	}
	t.Table(headers, rows)
}
