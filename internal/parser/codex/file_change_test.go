package codex

import (
	"strings"
	"testing"

	"github.com/assaio/assaio/internal/usage"
)

const (
	rolloutHead = `{"type":"session_meta","payload":{"id":"c7","cwd":"/home/dev/app7","timestamp":"2026-10-01T09:00:00Z"}}
{"type":"turn_context","payload":{"model":"gpt-5.1"}}
`
	closingCount = `{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":100,"cached_input_tokens":0,"output_tokens":50,"reasoning_output_tokens":0,"total_tokens":150}}}}
`
)

// fileChange is one item_completed line carrying a FileChange item with the given id, status
// and changes object, in the shape a Codex build that writes no patch_apply_end records it.
func fileChange(id, status, changes string) string {
	return `{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"FileChange","id":"` + id + `","status":"` + status + `","changes":` + changes + `,"stdout":"","stderr":""}}}
`
}

// serverCall is a call to a tool a server exposes under the given bare name.
func serverCall(name string) string {
	return `{"type":"response_item","payload":{"type":"function_call","namespace":"mcp__filesystem__","name":"` + name + `","call_id":"call-9","arguments":"{}"}}
`
}

func patchApplyEndLine(callID, changes string) string {
	return `{"type":"event_msg","payload":{"type":"patch_apply_end","call_id":"` + callID + `","success":true,"changes":` + changes + `}}
`
}

const (
	updateOne = `{"/repo/a.go":{"type":"update","unified_diff":"@@ -1,2 +1,3 @@\n keep\n-old\n+new\n+more","move_path":null}}`
	addThree  = `{"/repo/b.go":{"type":"add","content":"one\ntwo\nthree\n"}}`
	dropTwo   = `{"/repo/c.go":{"type":"delete","content":"one\ntwo"}}`
)

func TestParseFileChangeItemCountsAsAPatchApplication(t *testing.T) {
	tests := []struct {
		name  string
		lines string
		want  usage.Record
		skip  int
	}{
		{
			name:  "an update counts its diff body",
			lines: fileChange("exec-1", "completed", updateOne),
			want:  usage.Record{LinesAdded: 2, LinesRemoved: 1, Edits: 1, ToolCalls: 1, ToolWrites: 1},
		},
		{
			name:  "an added file counts its whole body",
			lines: fileChange("exec-1", "completed", addThree),
			want:  usage.Record{LinesAdded: 3, Edits: 1, ToolCalls: 1, ToolWrites: 1},
		},
		{
			name:  "a deleted file counts its body as removed",
			lines: fileChange("exec-1", "completed", dropTwo),
			want:  usage.Record{LinesRemoved: 2, Edits: 1, ToolCalls: 1, ToolWrites: 1},
		},
		{
			name:  "a call another source's table classes as a write is not this patch",
			lines: serverCall("write_file") + fileChange("exec-1", "completed", updateOne),
			want:  usage.Record{LinesAdded: 2, LinesRemoved: 1, Edits: 1, ToolCalls: 2, ToolWrites: 1},
		},
		{
			name:  "two items are two applications",
			lines: fileChange("exec-1", "completed", updateOne) + fileChange("exec-2", "completed", addThree),
			want:  usage.Record{LinesAdded: 5, LinesRemoved: 1, Edits: 2, ToolCalls: 2, ToolWrites: 2},
		},
		{
			name:  "a later item removing an earlier one's lines is rework",
			lines: fileChange("exec-1", "completed", addThree) + fileChange("exec-2", "completed", `{"/repo/b.go":{"type":"update","unified_diff":"@@ -1,3 +1,1 @@\n one\n-two\n-three"}}`),
			want:  usage.Record{LinesAdded: 3, LinesRemoved: 2, Edits: 2, ToolCalls: 2, ToolWrites: 2, ReworkLines: 2},
		},
		{
			name:  "one application reported as an item and then as an event is one",
			lines: fileChange("exec-1", "completed", updateOne) + patchApplyEndLine("exec-1", updateOne),
			want:  usage.Record{LinesAdded: 2, LinesRemoved: 1, Edits: 1, ToolCalls: 1, ToolWrites: 1},
		},
		{
			name:  "one application reported as an event and then as an item is one",
			lines: patchApplyEndLine("exec-1", updateOne) + fileChange("exec-1", "completed", updateOne),
			want:  usage.Record{LinesAdded: 2, LinesRemoved: 1, Edits: 1, ToolCalls: 1, ToolWrites: 1},
		},
		{
			name:  "an item and an event under different ids are two applications",
			lines: fileChange("exec-1", "completed", updateOne) + patchApplyEndLine("exec-2", addThree),
			want:  usage.Record{LinesAdded: 5, LinesRemoved: 1, Edits: 2, ToolCalls: 2, ToolWrites: 2},
		},
		{
			name:  "one record repeating an id is not the other record of that application",
			lines: patchApplyEndLine("exec-1", updateOne) + patchApplyEndLine("exec-1", addThree),
			want:  usage.Record{LinesAdded: 5, LinesRemoved: 1, Edits: 2, ToolCalls: 2, ToolWrites: 2},
		},
		{
			name:  "applications with no id cannot be matched and each counts",
			lines: fileChange("", "completed", updateOne) + fileChange("", "completed", updateOne),
			want:  usage.Record{LinesAdded: 4, LinesRemoved: 2, Edits: 2, ToolCalls: 2, ToolWrites: 2, ReworkLines: 1},
		},
		{
			name:  "an application that failed is an attempt and a tool error, with no lines",
			lines: fileChange("exec-1", "failed", updateOne),
			want:  usage.Record{ToolCalls: 1, ToolWrites: 1, ToolErrors: 1},
		},
		{
			name:  "an application that was declined reads as one that failed",
			lines: fileChange("exec-1", "declined", updateOne),
			want:  usage.Record{ToolCalls: 1, ToolWrites: 1, ToolErrors: 1},
		},
		{
			name:  "a failed application reported both ways is one",
			lines: fileChange("exec-1", "failed", updateOne) + strings.Replace(patchApplyEndLine("exec-1", updateOne), `"success":true`, `"success":false`, 1),
			want:  usage.Record{ToolCalls: 1, ToolWrites: 1, ToolErrors: 1},
		},
		{
			name: "a status with no known outcome is skipped, and so is none",
			lines: fileChange("exec-1", "in_progress", updateOne) + `{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"FileChange","id":"exec-2","changes":` + updateOne + `}}}
`,
			want: usage.Record{},
			skip: 2,
		},
		{
			name: "an item of another type is filtered whatever it carries",
			lines: `{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"CommandExecution","id":"exec-1","status":"completed","changes":"none"}}}
{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"Reasoning","id":"r1"}}}
{"type":"event_msg","payload":{"type":"item_completed","item":"FileChange"}}
{"type":"event_msg","payload":{"type":"item_completed"}}
`,
			want: usage.Record{},
		},
		{
			name:  "a FileChange item whose changes cannot be read is skipped",
			lines: fileChange("exec-1", "completed", `["/repo/a.go"]`),
			want:  usage.Record{},
			skip:  1,
		},
		{
			name: "a FileChange item whose id cannot be read is skipped",
			lines: `{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"FileChange","id":7,"status":"completed","changes":` + updateOne + `}}}
`,
			want: usage.Record{},
			skip: 1,
		},
		{
			name: "a completed item with no changes is an edit of no lines, as the event is",
			lines: `{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"FileChange","id":"exec-1","status":"completed"}}}
`,
			want: usage.Record{Edits: 1, ToolCalls: 1, ToolWrites: 1},
		},
		{
			name:  "one malformed file does not drop the others",
			lines: fileChange("exec-1", "completed", `{"/repo/a.go":7,"/repo/b.go":{"type":"add","content":"one\ntwo\nthree\n"}}`),
			want:  usage.Record{LinesAdded: 3, Edits: 1, ToolCalls: 1, ToolWrites: 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recs, skipped, err := Parse(strings.NewReader(rolloutHead + tt.lines + closingCount))
			if err != nil {
				t.Fatal(err)
			}
			if skipped != tt.skip {
				t.Fatalf("skipped = %d, want %d", skipped, tt.skip)
			}
			if len(recs) != 1 {
				t.Fatalf("got %d records, want 1: %+v", len(recs), recs)
			}
			got := usage.Record{
				LinesAdded: recs[0].LinesAdded, LinesRemoved: recs[0].LinesRemoved, Edits: recs[0].Edits,
				ToolCalls: recs[0].ToolCalls, ToolWrites: recs[0].ToolWrites, ToolErrors: recs[0].ToolErrors,
				ReworkLines: recs[0].ReworkLines,
			}
			if got != tt.want {
				t.Fatalf("activity = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// TestParseFileChangeItemRecordsOneEditStepPerFile: the step sequence is the second reading of
// the same scan, so it must show the application the record counted, once.
func TestParseFileChangeItemRecordsOneEditStepPerFile(t *testing.T) {
	changes := `{"/repo/a.go":{"type":"update","unified_diff":"@@ -1 +1 @@\n-old\n+new"},"/repo/b.go":{"type":"add","content":"one\n"}}`
	tests := []struct {
		name    string
		lines   string
		outcome string
	}{
		{"the item alone", fileChange("exec-1", "completed", changes), usage.OutcomeOK},
		{"the item and its event", fileChange("exec-1", "completed", changes) + patchApplyEndLine("exec-1", changes), usage.OutcomeOK},
		{"an item that failed", fileChange("exec-1", "failed", changes), usage.OutcomeError},
		{"the item beside a server's write_file call", serverCall("write_file") + fileChange("exec-1", "completed", changes), usage.OutcomeOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, steps, _, err := ParseAll(strings.NewReader(rolloutHead + tt.lines + closingCount))
			if err != nil {
				t.Fatal(err)
			}
			var edits []usage.Step
			for i := range steps {
				if steps[i].Kind == usage.StepEdit {
					edits = append(edits, steps[i])
				}
			}
			if len(edits) != 2 {
				t.Fatalf("got %d edit steps, want one per changed file (2): %+v", len(edits), edits)
			}
			if edits[0].TargetRef == edits[1].TargetRef {
				t.Fatalf("two files share one target: %+v", edits)
			}
			for i := range edits {
				if edits[i].Outcome != tt.outcome {
					t.Fatalf("edit step %d outcome = %q, want %q", i, edits[i].Outcome, tt.outcome)
				}
			}
		})
	}
}
