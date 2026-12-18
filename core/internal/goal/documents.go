package goal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"trama/core/internal/projectdata"
)

// The approved task archive is the source of truth for the document library.
// A missing Markdown file can be reconstructed from any accepted report.
func (s *Service) attachDocument(info *Info) {
	if info.State != accepted || info.Kind.IsDevelopment() || info.Result == nil {
		return
	}
	path := filepath.Join(projectdata.Directory(s.dataRoot, info.ProjectID), "Documents", info.ID+".md")
	markdown := info.Result.documentMarkdown()
	info.DocumentPath, info.DocumentModified = "", false
	existing, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if writeErr := projectdata.Write(path, []byte(markdown), false); writeErr != nil && !errors.Is(writeErr, os.ErrExist) {
			return
		}
		existing, err = os.ReadFile(path)
	}
	if err != nil {
		return
	}
	info.DocumentPath = path
	info.DocumentModified = string(existing) != markdown
}

func (result TaskResult) documentMarkdown() string {
	var document strings.Builder
	document.WriteString(result.Markdown)
	if len(result.Items) == 0 {
		return document.String()
	}
	document.WriteString("\n\n## Follow-up tasks\n")
	for _, item := range result.Items {
		fmt.Fprintf(&document, "\n### %s\n\n- Type: %s\n", item.Title, item.Kind)
		if item.Severity != "" {
			fmt.Fprintf(&document, "- Severity: %s\n", item.Severity)
		}
		if item.File != "" {
			fmt.Fprintf(&document, "- Reference: %s", item.File)
			if item.Line > 0 {
				fmt.Fprintf(&document, ":%d", item.Line)
			}
			document.WriteByte('\n')
		}
		if len(item.DependsOn) > 0 {
			fmt.Fprintf(&document, "- Prerequisites: %v\n", item.DependsOn)
		}
		fmt.Fprintf(&document, "\n%s\n", item.Objective)
	}
	return document.String()
}
