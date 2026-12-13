package goal

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCodexStreamKeepsReviewAndSkipsPrivateToolData(t *testing.T) {
	input := strings.Join([]string{
		`{"type":"turn.started"}`,
		`{"type":"item.completed","item":{"type":"reasoning","text":"internal"}}`,
		`{"type":"item.started","item":{"id":"a","type":"command_execution","command":"rg private_argument"}}`,
		"{\"type\":\"item.started\",\"item\":{\"id\":\"b\",\"type\":\"command_execution\",\"command\":\"/bin/zsh -lc 'GOCACHE=private_cache go test -coverprofile=private_argument ./...'\"}}",
		`{"type":"item.completed","item":{"id":"b","type":"command_execution","aggregated_output":"private output","exit_code":0}}`,
		`{"type":"item.completed","item":{"id":"a","type":"command_execution","aggregated_output":"operation not permitted: private output","exit_code":1}}`,
		`{"type":"item.completed","item":{"type":"command_execution","aggregated_output":"` + strings.Repeat("x", 300000) + `"}}`,
		`{"type":"item.completed","item":{"type":"file_change","changes":[{"path":"/checkout/slug.go","kind":"add"},{"path":"slug_test.go","kind":"update"}]}}`,
		`{"type":"item.completed","item":{"type":"agent_message","text":"Aggiornato slug.go"}}`,
		`{"type":"turn.completed"}`,
	}, "\n")
	var goal execution
	result, err := readCodex(strings.NewReader(input), "/checkout", goal.addEvent)
	if err != nil || !result.completed || result.failed || result.finalMessage != "Aggiornato slug.go" {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
	activity := goal.info.Activity
	if len(activity) != 5 || activity[1].Message != "Ricerca nel progetto" || activity[1].State != "failed" ||
		activity[1].ExitCode == nil || *activity[1].ExitCode != 1 || activity[1].Detail != "Permesso negato durante l’esecuzione." ||
		activity[2].Message != "Copertura dei test Go" || activity[2].Kind != "check" || activity[2].State != "succeeded" ||
		activity[3].Message != "2 file aggiornati" || activity[3].Detail != "slug.go · slug_test.go" {
		t.Fatalf("unexpected activity: %+v", activity)
	}
	stored, err := json.Marshal(activity)
	if err != nil {
		t.Fatal(err)
	}
	for _, excluded := range []string{"private_argument", "private_cache", "private output", "internal", "/checkout"} {
		if strings.Contains(string(stored), excluded) {
			t.Fatalf("activity exposes %q: %s", excluded, stored)
		}
	}
}

func TestCommandActivityPreservesImportantEventsAndSnapshots(t *testing.T) {
	var task execution
	task.addEvent(ActivityUpdate{Kind: "message", Message: "Sto verificando il progetto."})
	task.addEvent(ActivityUpdate{Kind: "check", Message: "Test Go", State: running, itemID: "test"})
	previous := task.info.Activity
	for i := 0; i < 95; i++ {
		task.addEvent(ActivityUpdate{Kind: "command", Message: "Ricerca nel progetto", State: "succeeded"})
	}
	task.addEvent(ActivityUpdate{Kind: "command", State: "succeeded", itemID: "test"})
	if len(task.info.Activity) != 80 || task.info.Activity[0].Kind != "message" || task.info.Activity[1].Kind != "check" ||
		task.info.Activity[1].ID != previous[1].ID || task.info.Activity[1].State != "succeeded" || previous[1].State != running {
		t.Fatalf("activity update lost an important event or modified a snapshot: %+v", task.info.Activity[:2])
	}
	task.addEvent(ActivityUpdate{Kind: "command", Message: "Comando shell", State: running, itemID: "unfinished"})
	beforeStop := task.info.Activity
	task.finishActivity(interrupted)
	if task.info.Activity[len(task.info.Activity)-1].State != interrupted || beforeStop[len(beforeStop)-1].State != running {
		t.Fatal("unfinished command was not marked as interrupted without modifying its previous snapshot")
	}
}

func TestCommandLabelAvoidsGuessingAcrossShellExpressions(t *testing.T) {
	for _, command := range []string{"echo go test", "go test || true", "/bin/bash -lc 'go test && true'"} {
		if kind, label := commandLabel(command); kind != "command" || label != "Comando shell" {
			t.Fatalf("misclassified %q as %s, %s", command, kind, label)
		}
	}
}
