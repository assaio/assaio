package codex

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"testing"
)

// patchEventAsItem rewrites every patch_apply_end line of a rollout into the FileChange item
// Codex persists for the same application: the item's id is the event's call_id, its changes
// are the event's, and success becomes a status of completed or failed. It reports how many
// lines it rewrote.
func patchEventAsItem(t *testing.T, rollout []byte) ([]byte, int) {
	t.Helper()
	var out bytes.Buffer
	rewritten := 0
	for i, line := range bytes.Split(bytes.TrimRight(rollout, "\n"), []byte("\n")) {
		var d map[string]json.RawMessage
		var p struct {
			Type    string          `json:"type"`
			CallID  string          `json:"call_id"`
			Success bool            `json:"success"`
			Changes json.RawMessage `json:"changes"`
		}
		if json.Unmarshal(line, &d) != nil || json.Unmarshal(d["payload"], &p) != nil || p.Type != "patch_apply_end" {
			out.Write(line)
			out.WriteByte('\n')
			continue
		}
		status := patchFailed
		if p.Success {
			status = patchCompleted
		}
		id := p.CallID
		if id == "" {
			id = "exec-" + strconv.Itoa(i)
		}
		payload, err := json.Marshal(map[string]any{
			"type": "item_completed",
			"item": map[string]any{"type": fileChangeItem, "id": id, "changes": p.Changes, "status": status},
		})
		if err != nil {
			t.Fatal(err)
		}
		d["payload"] = payload
		item, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(item)
		out.WriteByte('\n')
		rewritten++
	}
	return out.Bytes(), rewritten
}

// TestAPatchReadsTheSameAsAnEventAndAsAnItem: the two records are one fact in two shapes, so a
// rollout must yield the same records and the same step sequence whichever one it carries.
func TestAPatchReadsTheSameAsAnEventAndAsAnItem(t *testing.T) {
	for _, path := range []string{
		"testdata/rollout.jsonl",
		"../../calibration/testdata/codex/rollout.jsonl",
		"../../calibration/testdata/codex/sequence.jsonl",
	} {
		t.Run(path, func(t *testing.T) {
			asEvents, err := os.ReadFile(path) //nolint:gosec // a capture path this file lists
			if err != nil {
				t.Fatal(err)
			}
			asItems, rewritten := patchEventAsItem(t, asEvents)
			if rewritten == 0 {
				t.Fatal("the capture holds no patch application, so it compares nothing")
			}
			wantRecs, wantSteps, wantSkipped, err := ParseAll(bytes.NewReader(asEvents))
			if err != nil {
				t.Fatal(err)
			}
			gotRecs, gotSteps, gotSkipped, err := ParseAll(bytes.NewReader(asItems))
			if err != nil {
				t.Fatal(err)
			}
			if gotSkipped != wantSkipped {
				t.Errorf("skipped = %d as items, %d as events", gotSkipped, wantSkipped)
			}
			if !reflect.DeepEqual(gotRecs, wantRecs) {
				t.Errorf("records differ:\nas items  %+v\nas events %+v", gotRecs, wantRecs)
			}
			if !reflect.DeepEqual(gotSteps, wantSteps) {
				t.Errorf("steps differ:\nas items  %+v\nas events %+v", gotSteps, wantSteps)
			}
		})
	}
}
