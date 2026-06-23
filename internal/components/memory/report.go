package memory

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ReportOptions controls the memory report/doctor view.
type ReportOptions struct {
	ProjectPath string
	Now         time.Time
}

// Report summarizes the persistence layer QATES agents should use.
type Report struct {
	GeneratedAt     time.Time `json:"generated_at"`
	ProjectPath     string    `json:"project_path"`
	ProjectName     string    `json:"project_name"`
	ActiveBackend   Backend   `json:"active_backend"`
	EngramDetected  bool      `json:"engram_detected"`
	EngramSource    string    `json:"engram_source,omitempty"`
	EngramPath      string    `json:"engram_path,omitempty"`
	FileAvailable   bool      `json:"file_available"`
	FilePath        string    `json:"file_path,omitempty"`
	Topics          []Topic   `json:"topics,omitempty"`
	Recommendations []string  `json:"recommendations,omitempty"`
}

// Topic is one saved file-fallback topic for the current project.
type Topic struct {
	TopicKey  string    `json:"topic_key"`
	Path      string    `json:"path"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	SizeBytes int64     `json:"size_bytes"`
}

// RunReport detects the active backend and lists file-fallback topics.
func RunReport(opts ReportOptions) (*Report, error) {
	if opts.ProjectPath == "" {
		opts.ProjectPath = "."
	}
	if opts.Now.IsZero() {
		opts.Now = time.Now()
	}
	abs, err := filepath.Abs(opts.ProjectPath)
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}

	status := DetectIn(home)
	name := projectSlug(abs)
	r := &Report{
		GeneratedAt:    opts.Now,
		ProjectPath:    abs,
		ProjectName:    name,
		ActiveBackend:  status.Active(),
		EngramDetected: status.Engram,
		EngramSource:   status.Source,
		EngramPath:     status.EngramPath,
		FileAvailable:  status.File,
		FilePath:       status.FilePath,
	}
	r.Topics = listTopics(status.FilePath, name)
	r.Recommendations = recommendationsFor(r)
	return r, nil
}

func projectSlug(path string) string {
	base := strings.ToLower(filepath.Base(filepath.Clean(path)))
	base = strings.TrimSuffix(base, ".git")
	base = strings.ReplaceAll(base, " ", "-")
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "project"
	}
	return base
}

func listTopics(root, project string) []Topic {
	if root == "" || project == "" {
		return nil
	}
	projectRoot := filepath.Join(root, "qates", "project", project)
	entries, err := os.ReadDir(projectRoot)
	if err != nil {
		return nil
	}
	topics := make([]Topic, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".md" {
			continue
		}
		path := filepath.Join(projectRoot, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".md")
		topics = append(topics, Topic{
			TopicKey:  "qates/project/" + project + "/" + name,
			Path:      path,
			UpdatedAt: info.ModTime(),
			SizeBytes: info.Size(),
		})
	}
	sort.Slice(topics, func(i, j int) bool {
		return topics[i].TopicKey < topics[j].TopicKey
	})
	return topics
}

func recommendationsFor(r *Report) []string {
	var recs []string
	switch r.ActiveBackend {
	case BackendEngram:
		if len(r.Topics) == 0 {
			recs = append(recs, "Run a QA task with QATES and verify the mandatory memory checkpoint saves reusable discoveries.")
		}
	case BackendFile:
		recs = append(recs, "Install/configure Engram MCP for semantic search; file fallback is working but less powerful.")
	case BackendNone:
		recs = append(recs, "Run `qates install` or ensure HOME is writable so QATES can create ~/.qates/memory/.")
	}
	return recs
}

// WriteJSON emits the machine-readable report.
func (r *Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// WriteHuman emits the report for terminal use.
func (r *Report) WriteHuman(w io.Writer) {
	fmt.Fprintln(w, "QATES Memory Report")
	fmt.Fprintln(w, strings.Repeat("-", 19))
	fmt.Fprintf(w, "Project path:    %s\n", r.ProjectPath)
	fmt.Fprintf(w, "Project name:    %s\n", r.ProjectName)
	fmt.Fprintf(w, "Active backend:  %s\n", r.ActiveBackend)
	fmt.Fprintf(w, "Engram detected: %s\n", yesNo(r.EngramDetected))
	if r.EngramDetected {
		fmt.Fprintf(w, "Engram source:   %s\n", r.EngramSource)
		fmt.Fprintf(w, "Engram path:     %s\n", r.EngramPath)
	}
	fmt.Fprintf(w, "File fallback:   %s\n", yesNo(r.FileAvailable))
	if r.FilePath != "" {
		fmt.Fprintf(w, "File path:       %s\n", r.FilePath)
	}

	fmt.Fprintln(w)
	fmt.Fprintln(w, "Saved topics:")
	if len(r.Topics) == 0 {
		fmt.Fprintln(w, "  (none for this project yet)")
	} else {
		for _, topic := range r.Topics {
			fmt.Fprintf(w, "  - %s (%d bytes)\n", topic.TopicKey, topic.SizeBytes)
		}
	}

	if len(r.Recommendations) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Recommended actions:")
		for _, rec := range r.Recommendations {
			fmt.Fprintf(w, "  - %s\n", rec)
		}
	}
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}
