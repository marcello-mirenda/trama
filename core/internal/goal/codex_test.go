package goal

import (
	"strings"
	"testing"
)

func TestCodexStreamKeepsReviewAndSkipsPrivateToolData(t *testing.T) {
	input := strings.Join([]string{
		`{"type":"turn.started"}`,
		`{"type":"item.completed","item":{"type":"reasoning","text":"internal"}}`,
		`{"type":"item.completed","item":{"type":"command_execution","command":"private command","aggregated_output":"private output","exit_code":0}}`,
		`{"type":"item.completed","item":{"type":"command_execution","aggregated_output":"` + strings.Repeat("x", 300000) + `"}}`,
		`{"type":"item.completed","item":{"type":"file_change","changes":[{"path":"slug.go"}]}}`,
		`{"type":"item.completed","item":{"type":"agent_message","text":"Aggiornato slug.go"}}`,
		`{"type":"turn.completed"}`,
	}, "\n")
	var activity []ActivityUpdate
	result, err := readCodex(strings.NewReader(input), func(event ActivityUpdate) { activity = append(activity, event) })
	if err != nil || !result.completed || result.failed || result.finalMessage != "Aggiornato slug.go" {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
	if len(activity) != 4 || activity[1].Message != "Comando terminato con codice 0." || activity[2].Message != "File aggiornato: slug.go" {
		t.Fatalf("unexpected activity: %+v", activity)
	}
}
