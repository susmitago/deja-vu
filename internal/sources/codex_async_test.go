package sources

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	codexAsyncMeta     = `{"timestamp":"2026-12-20T10:00:00Z","type":"session_meta","payload":{"id":"async-session","cwd":"/work/demo"}}`
	codexAsyncUser     = `{"timestamp":"2026-12-20T10:00:01Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Check the build."}]}}`
	codexAsyncQuestion = `{"timestamp":"2026-12-20T10:00:02Z","type":"event_msg","payload":{"type":"item_completed","turn_id":"t1","item":{"type":"AgentMessage","id":"a1","delivery":"async","phase":"final_answer","content":[{"type":"Text","text":"Which target?"}]}}}`
	codexAsyncReply    = `{"timestamp":"2026-12-20T10:00:03Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"The release one."}]}}`
)

func codexTurns(t *testing.T, offset int64, lines ...string) []string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "rollout-2026-12-20T10-00-00-async-session.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ss, err := ParseCodexRolloutFromOffset(p, offset)
	if err != nil || len(ss) != 1 {
		t.Fatalf("parse: %v, %#v", err, ss)
	}
	var got []string
	for _, m := range ss[0].Messages {
		got = append(got, m.Role+": "+m.Text)
	}
	return got
}

// An async question is written as an event alone, so it is the one event that
// must be read next to the roled stream (#6974).
func TestCodexAsyncAgentMessageIsIndexed(t *testing.T) {
	want := []string{"user: Check the build.", "assistant: Which target?", "user: The release one."}
	if got := codexTurns(t, 0, codexAsyncMeta, codexAsyncUser, codexAsyncQuestion, codexAsyncReply); !slices.Equal(got, want) {
		t.Fatalf("turns = %q, want %q", got, want)
	}
	head := int64(len(codexAsyncMeta) + len(codexAsyncUser) + 2)
	if got := codexTurns(t, head, codexAsyncMeta, codexAsyncUser, codexAsyncQuestion, codexAsyncReply); !slices.Equal(got, want[1:]) {
		t.Fatalf("appended turns = %q, want %q", got, want[1:])
	}
}

// Any other completed item has a response_item of its own and stays a copy.
func TestCodexFinishedAgentMessageStaysACopy(t *testing.T) {
	event := strings.Replace(codexAsyncQuestion, `"delivery":"async",`, "", 1)
	item := `{"timestamp":"2026-12-20T10:00:02Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Which target?"}]}}`
	want := []string{"user: Check the build.", "assistant: Which target?"}
	if got := codexTurns(t, 0, codexAsyncMeta, codexAsyncUser, event, item); !slices.Equal(got, want) {
		t.Fatalf("turns = %q, want %q", got, want)
	}
}

// A rollout that carries its turns as events alone keeps them all.
func TestCodexAsyncMessageKeepsAnEventOnlyRollout(t *testing.T) {
	user := `{"timestamp":"2026-12-20T10:00:01Z","type":"event_msg","payload":{"type":"user_message","message":"Check the build."}}`
	agent := `{"timestamp":"2026-12-20T10:00:03Z","type":"event_msg","payload":{"type":"agent_message","message":"Building it."}}`
	want := []string{"user: Check the build.", "assistant: Which target?", "assistant: Building it."}
	if got := codexTurns(t, 0, codexAsyncMeta, user, codexAsyncQuestion, agent); !slices.Equal(got, want) {
		t.Fatalf("turns = %q, want %q", got, want)
	}
}
