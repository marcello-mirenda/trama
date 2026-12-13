package goal

import (
	"bytes"
	"context"
	"testing"
	"time"
)

func TestOutputLimitAcrossWrites(t *testing.T) {
	var output testOutput
	for i, data := range [][]byte{bytes.Repeat([]byte("a"), maxTestOutput-1), []byte("bc"), []byte("d")} {
		n, err := output.Write(data)
		if err != nil || n != len(data) {
			t.Fatalf("write %d: %d bytes, %v", i, n, err)
		}
		if output.truncated != (i > 0) {
			t.Fatalf("write %d: truncated=%v", i, output.truncated)
		}
	}
	if output.buffer.Len() != maxTestOutput || !bytes.HasSuffix(output.buffer.Bytes(), []byte("ab")) {
		t.Fatal("expected the first maxTestOutput bytes")
	}
}

func TestVerifyExpiredContext(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	expired, stop := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer stop()
	for ctx, want := range map[context.Context]string{canceled: "interrupted", expired: "timedOut"} {
		got := verify(ctx, t.TempDir(), "exit 0", "revision")
		if got.Status != want || got.ExitCode != nil {
			t.Errorf("want %s without exit code, got %+v", want, got)
		}
	}
}
