// Check external links together so Lychee can share its per-host rate limits.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type finding struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	URL     string `json:"url"`
	Code    int    `json:"code,omitempty"`
	Message string `json:"message"`
}

type report struct {
	Status    string    `json:"status"`
	Documents int       `json:"documents"`
	Affected  int       `json:"affected_documents"`
	Findings  []finding `json:"findings"`
	Error     string    `json:"error,omitempty"`
}

type link struct {
	URL    string
	Span   struct{ Line int }
	Status struct {
		Text string
		Code int
	}
}

func parse(data []byte, exit, count int) (report, error) {
	var stats struct {
		Errors   *int              `json:"errors"`
		Timeouts int               `json:"timeouts"`
		Failures map[string][]link `json:"error_map"`
		TimedOut map[string][]link `json:"timeout_map"`
	}
	r := report{Status: "clean", Documents: count, Findings: []finding{}}
	if err := json.Unmarshal(data, &stats); err != nil || stats.Errors == nil || (exit != 0 && exit != 2) {
		return r, fmt.Errorf("Lychee failed or returned invalid JSON (exit %d)", exit)
	}
	affected := map[string]bool{}
	for _, group := range []map[string][]link{stats.Failures, stats.TimedOut} {
		for file, links := range group {
			for _, l := range links {
				affected[file] = true
				r.Findings = append(r.Findings, finding{strings.TrimPrefix(file, "./"), l.Span.Line, l.URL, l.Status.Code, l.Status.Text})
			}
		}
	}
	if len(r.Findings) == 0 && (exit != 0 || *stats.Errors+stats.Timeouts > 0) {
		return r, fmt.Errorf("Lychee reported errors without link details (exit %d)", exit)
	}
	r.Affected = len(affected)
	if r.Affected > 0 {
		r.Status = "findings"
	}
	sort.Slice(r.Findings, func(i, j int) bool {
		a, b := r.Findings[i], r.Findings[j]
		priority := func(code int) bool { return code == 404 || code == 410 }
		if priority(a.Code) != priority(b.Code) {
			return priority(a.Code)
		}
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.URL < b.URL
	})
	return r, nil
}

func scan() (report, error) {
	var files []string
	if json.Unmarshal([]byte(os.Getenv("FILES")), &files) != nil || len(files) == 0 {
		return report{}, fmt.Errorf("expected a nonempty JSON array of files")
	}
	args := []string{"--no-progress", "--format", "json", "--scheme", "http", "--scheme", "https", "--config", "/etc/lychee.toml"}
	if config := os.Getenv("CONFIG"); config != "" {
		if !filepath.IsLocal(config) {
			return report{}, fmt.Errorf("expected a repository config path")
		}
		args = append(args, "--config", config)
	}
	for _, file := range files {
		info, err := os.Lstat(file)
		if !filepath.IsLocal(file) || err != nil || !info.Mode().IsRegular() {
			return report{}, fmt.Errorf("invalid document path: %q", file)
		}
		args = append(args, "./"+file)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/lychee", args...)
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return report{}, ctx.Err()
	}
	if err != nil && cmd.ProcessState.ExitCode() != 2 {
		if status, ok := err.(*exec.ExitError); ok {
			return report{}, fmt.Errorf("Lychee: %w: %.1000s", err, status.Stderr)
		}
		return report{}, err
	}
	return parse(data, cmd.ProcessState.ExitCode(), len(files))
}

func summary(r report) string {
	var s strings.Builder
	fmt.Fprintf(&s, "### External links (advisory): %s\n\n", r.Status)
	if r.Error != "" {
		return s.String() + "<pre>" + html.EscapeString(r.Error) + "</pre>\n"
	}
	fmt.Fprintf(&s, "%d documents · %d with alerts · %d findings. 404/410 first. Full details: `external-links.json`.\n\n", r.Documents, r.Affected, len(r.Findings))
	if len(r.Findings) > 0 {
		s.WriteString("<pre>\n")
		for _, f := range r.Findings[:min(50, len(r.Findings))] {
			line := fmt.Sprintf("%s:%d  %s  %s", f.File, f.Line, f.URL, f.Message)
			fmt.Fprintln(&s, html.EscapeString(fmt.Sprintf("%.1000s", line)))
		}
		s.WriteString("</pre>\n")
	}
	return s.String()
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--tool-version" {
		fmt.Println("lychee 0.24.2")
		return
	}
	r, err := scan()
	if err != nil {
		r.Status = "tool_error"
		r.Error = err.Error()
	}
	f, e := os.OpenFile("external-links.json", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		log.Fatal(e)
	}
	if e = json.NewEncoder(f).Encode(r); e != nil {
		log.Fatal(e)
	}
	if e = f.Close(); e != nil {
		log.Fatal(e)
	}
	if path := os.Getenv("GITHUB_STEP_SUMMARY"); path != "" {
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
		if e != nil {
			log.Fatal(e)
		}
		if _, e = f.WriteString(summary(r)); e != nil {
			log.Fatal(e)
		}
		if e = f.Close(); e != nil {
			log.Fatal(e)
		}
	}
	if err != nil {
		log.Fatal("Lychee failed; see external-links.json")
	}
	if r.Affected > 0 {
		fmt.Printf("::warning::External link findings in %d documents; see external-links.json\n", r.Affected)
	}
}
