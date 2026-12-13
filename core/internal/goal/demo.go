package goal

import (
	"context"
	"errors"
	"fmt"
	"os"
)

type DemoRunner struct{}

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
		name := "trama-proposta.md"
		if index > 1 {
			name = fmt.Sprintf("trama-proposta-%d.md", index)
		}
		file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, writeErr := fmt.Fprintf(file, "# Proposta dimostrativa\n\n%s\n", prompt)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return "", err
		}
		return fmt.Sprintf("L’agente dimostrativo ha scritto l’obiettivo in %s.", name), nil
	}
}
