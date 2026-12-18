package goal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"trama/core/internal/projectdata"
)

type DemoRunner struct{}

func (DemoRunner) runResult(ctx context.Context, directory string, info Info) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var markdown strings.Builder
	fmt.Fprintf(&markdown, "# Demo %s\n\n%s\n\nThis is a sample result for the Trama workflow.\n", info.Kind, info.Prompt)
	for _, item := range info.Clarifications {
		fmt.Fprintf(&markdown, "\n- %s %s\n", item.Question, item.Answer)
	}
	for _, round := range info.Feedback {
		fmt.Fprintf(&markdown, "\n## Feedback\n\n%s\n", round.Feedback)
	}
	items := []ResultItem{}
	switch info.Kind {
	case Review:
		items = append(items, ResultItem{Title: "Sample finding", Objective: "Investigate and address the sample finding from the demo review.", Kind: Development, Severity: "info"})
	case Planning:
		items = append(items, ResultItem{Title: "Implement the planned change", Objective: info.Prompt, Kind: Development},
			ResultItem{Title: "Review the implementation", Objective: "Review the implementation of the preceding task against its acceptance criteria.", Kind: Review, DependsOn: []int{1}})
	}
	data, err := json.MarshalIndent(TaskResult{Markdown: markdown.String(), Items: items}, "", "  ")
	if err != nil {
		return "", err
	}
	if err := projectdata.Write(filepath.Join(directory, info.resultPath()), append(data, '\n'), true); err != nil {
		return "", err
	}
	return "The demo agent prepared a sample task result.", nil
}

func (DemoRunner) Run(ctx context.Context, directory, prompt string, _ func(ActivityUpdate)) (string, error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return "", err
	}
	defer root.Close()
	for index := 1; ; index++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		name := "trama-proposal.md"
		if index > 1 {
			name = fmt.Sprintf("trama-proposal-%d.md", index)
		}
		file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, writeErr := fmt.Fprintf(file, "# Demo proposal\n\n%s\n", prompt)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return "", err
		}
		return fmt.Sprintf("The demo agent wrote the task objective to %s.", name), nil
	}
}
