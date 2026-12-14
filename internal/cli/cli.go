// Package cli holds output helpers shared by every command.
package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/itchyny/gojq"
)

// PrintJSON writes v as indented JSON.
func PrintJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// ApplyJQ runs a jq expression over v and prints each result.
func ApplyJQ(expr string, v any, w io.Writer) error {
	q, err := gojq.Parse(expr)
	if err != nil {
		return fmt.Errorf("invalid --jq expression: %w", err)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var input any
	if err := json.Unmarshal(raw, &input); err != nil {
		return err
	}
	iter := q.Run(input)
	for {
		out, ok := iter.Next()
		if !ok {
			return nil
		}
		if e, isErr := out.(error); isErr {
			return e
		}
		switch val := out.(type) {
		case string:
			fmt.Fprintln(w, val)
		default:
			b, err := json.Marshal(val)
			if err != nil {
				return err
			}
			fmt.Fprintln(w, string(b))
		}
	}
}

// Emit renders a command result: jq, then JSON, then the human table.
func Emit(w io.Writer, jsonMode bool, jq string, v any, headers []string, rows [][]string) error {
	switch {
	case jq != "":
		return ApplyJQ(jq, v, w)
	case jsonMode:
		return PrintJSON(w, v)
	default:
		Table(w, headers, rows)
		return nil
	}
}

// Table prints an aligned table.
func Table(w io.Writer, headers []string, rows [][]string) {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	if len(headers) > 0 {
		fmt.Fprintln(tw, strings.Join(headers, "\t"))
	}
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	tw.Flush()
}

// Bytes formats a byte count.
func Bytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// Time formats a Unix second timestamp in local time. Seafile reports mtime
// and ctime in seconds, and the client keeps them that way.
func Time(sec int64) string {
	if sec <= 0 {
		return "-"
	}
	return time.Unix(sec, 0).Format("2006-01-02 15:04")
}

// Confirm asks on stderr and reads y/yes from stdin.
func Confirm(prompt string) bool {
	fmt.Fprintf(os.Stderr, "%s [y/N] ", prompt)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}
