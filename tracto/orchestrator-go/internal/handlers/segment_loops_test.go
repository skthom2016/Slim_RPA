package handlers

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"tracto/orchestrator/internal/db/dbtest"
)

// Segment 1 runs once, segments 2 to 4 are the loop (2 asks for the next item, 4 is the finally
// part), segment 5 runs after the loop.
func loopScript(loop string) string {
	return `{"id":"lp","name":"Loop","version":"1.0.0","params":{"sheet":"s.xlsx"},
 "loops":[` + loop + `],
 "segments":[
 {"name":"Start","runtime":"terminal","steps":[{}]},
 {"name":"Next item","runtime":"terminal","steps":[{}]},
 {"name":"Work","runtime":"browser","steps":[{}]},
 {"name":"Record","runtime":"desktop","steps":[{}]},
 {"name":"Summary","runtime":"terminal","steps":[{}]}]}`
}

const standardLoop = `{"name":"items","from":2,"to":4,
 "breakWhen":{"left":"${param.next.done}","op":"equals","right":"true"},"finallyFrom":4}`

func loopDB(t *testing.T, loop string) (*sql.DB, string) {
	t.Helper()
	return loopDBFor(t, loopScript(loop))
}

func loopDBFor(t *testing.T, raw string) (*sql.DB, string) {
	t.Helper()
	d := dbtest.Open(t)
	s, err := parseSegmentedScript([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO ArtifactContents(ArtifactId,Version,Payload) VALUES('lp','1.0.0',$1)`, []byte(raw)); err != nil {
		t.Fatal(err)
	}
	runID, err := startSegmentedRun(d, s, runSpec{})
	if err != nil {
		t.Fatal(err)
	}
	return d, runID
}

// step ends the queued segment run with the given state and outputs, and checks which segment
// and pass it was. It returns the params that run was given.
func step(t *testing.T, d *sql.DB, parentID string, wantIndex, wantPass int, state string, outputs map[string]string) map[string]string {
	t.Helper()
	var id, paramsJSON string
	var idx, pass int
	if err := d.QueryRow(`SELECT Id,SegmentIndex,SegmentPass,ParamsJson FROM RunRecords WHERE ParentRunId=$1 AND State='Queued'`,
		parentID).Scan(&id, &idx, &pass, &paramsJSON); err != nil {
		t.Fatalf("no queued segment (want segment %d pass %d): %v", wantIndex+1, wantPass, err)
	}
	if idx != wantIndex || pass != wantPass {
		t.Fatalf("queued segment %d pass %d, want segment %d pass %d", idx+1, pass, wantIndex+1, wantPass)
	}
	for k, v := range outputs {
		d.Exec(upsertRunOutput, id, k, v, nowStr())
	}
	d.Exec(`UPDATE RunRecords SET State=$1 WHERE Id=$2`, state, id)
	if state != "Succeeded" {
		d.Exec(`INSERT INTO FinalResultRecords(Id,RunId,AttemptId,TerminalState,NeedsAttention,ErrorMessage,EvidenceRefsJson,CompletedAt)
		    VALUES($1,$1,'',$2,FALSE,'no such invoice','[]',$3)`, id, state, nowStr())
	}
	advanceSegments(d, id, state)
	params := map[string]string{}
	json.Unmarshal([]byte(paramsJSON), &params)
	return params
}

func parentState(d *sql.DB, id string) (string, string) {
	var state string
	var message sql.NullString
	d.QueryRow(`SELECT State FROM RunRecords WHERE Id=$1`, id).Scan(&state)
	d.QueryRow(`SELECT ErrorMessage FROM FinalResultRecords WHERE RunId=$1`, id).Scan(&message)
	return state, message.String
}

func item(id string) map[string]string { return map[string]string{"next.done": "false", "next.Id": id} }

var done = map[string]string{"next.done": "true"}

func TestSegmentLoopRunsAPassPerItemThenLeaves(t *testing.T) {
	d, run := loopDB(t, standardLoop)
	step(t, d, run, 0, 0, "Succeeded", nil)
	step(t, d, run, 1, 1, "Succeeded", item("A"))
	if p := step(t, d, run, 2, 1, "Succeeded", nil); p["next.Id"] != "A" || p["loop.index"] != "1" {
		t.Fatalf("pass 1 work got %v", p)
	}
	step(t, d, run, 3, 1, "Succeeded", nil)
	step(t, d, run, 1, 2, "Succeeded", item("B"))
	if p := step(t, d, run, 2, 2, "Succeeded", nil); p["next.Id"] != "B" || p["loop.index"] != "2" {
		t.Fatalf("pass 2 work got %v", p)
	}
	step(t, d, run, 3, 2, "Succeeded", nil)
	step(t, d, run, 1, 3, "Succeeded", done) // no item left: break, skipping the rest of the pass
	step(t, d, run, 4, 0, "Succeeded", nil)

	if state, msg := parentState(d, run); state != "Succeeded" {
		t.Fatalf("parent %s %s", state, msg)
	}
	s := loadSegmentedScript(d, "lp", "1.0.0")
	sum := loopSummaries(d, run, s)
	if sum[0].Passes != 3 || sum[0].FailedPasses != 0 || sum[0].State != "ENDED" {
		t.Fatalf("summary %+v", sum)
	}
	if n := len(segmentRuns(d, run)); n != 9 {
		t.Fatalf("%d segment runs, want 9", n)
	}
}

func TestAFailedSegmentRunsTheFinallyPartAndTheLoopGoesOn(t *testing.T) {
	d, run := loopDB(t, standardLoop)
	step(t, d, run, 0, 0, "Succeeded", nil)
	step(t, d, run, 1, 1, "Succeeded", item("A"))
	step(t, d, run, 2, 1, "Failed", nil)
	p := step(t, d, run, 3, 1, "Succeeded", nil) // finally part
	if p["loop.failed"] != "true" || !strings.Contains(p["loop.error"], "no such invoice") {
		t.Fatalf("finally got %v", p)
	}
	if p := step(t, d, run, 1, 2, "Succeeded", done); p["loop.failed"] != "false" || p["loop.error"] != "" {
		t.Fatalf("pass 2 starts clean, got %v", p)
	}
	step(t, d, run, 4, 0, "Succeeded", nil)
	if state, _ := parentState(d, run); state != "Succeeded" {
		t.Fatalf("parent %s", state)
	}
	if sum := loopSummaries(d, run, loadSegmentedScript(d, "lp", "1.0.0")); sum[0].FailedPasses != 1 {
		t.Fatalf("summary %+v", sum)
	}
}

func TestOnErrorStopFailsTheRun(t *testing.T) {
	d, run := loopDB(t, strings.Replace(standardLoop, `"finallyFrom":4`, `"finallyFrom":4,"onError":"stop"`, 1))
	step(t, d, run, 0, 0, "Succeeded", nil)
	step(t, d, run, 1, 1, "Succeeded", item("A"))
	step(t, d, run, 2, 1, "Failed", nil)
	if state, _ := parentState(d, run); state != "Failed" {
		t.Fatalf("parent %s, want Failed", state)
	}
}

func TestMaxIterationsFailsTheRunWithLoopLimit(t *testing.T) {
	d, run := loopDB(t, strings.Replace(standardLoop, `"finallyFrom":4`, `"maxIterations":"2"`, 1))
	step(t, d, run, 0, 0, "Succeeded", nil)
	for pass := 1; pass <= 2; pass++ {
		step(t, d, run, 1, pass, "Succeeded", item("A"))
		step(t, d, run, 2, pass, "Succeeded", nil)
		step(t, d, run, 3, pass, "Succeeded", nil)
	}
	if state, msg := parentState(d, run); state != "Failed" || !strings.HasPrefix(msg, "LOOP_LIMIT") {
		t.Fatalf("parent %s %q, want Failed LOOP_LIMIT", state, msg)
	}
}

func TestValuesStoredInAPassAreGoneInTheNext(t *testing.T) {
	d, run := loopDB(t, standardLoop)
	step(t, d, run, 0, 0, "Succeeded", map[string]string{"start.value": "kept"})
	step(t, d, run, 1, 1, "Succeeded", item("A"))
	step(t, d, run, 2, 1, "Succeeded", map[string]string{"work.total": "99"})
	step(t, d, run, 3, 1, "Succeeded", nil)
	p := step(t, d, run, 1, 2, "Succeeded", item("B"))
	if _, ok := p["work.total"]; ok {
		t.Fatalf("pass 2 still sees work.total: %v", p)
	}
	if p["start.value"] != "kept" {
		t.Fatalf("a value from before the loop must stay: %v", p)
	}
}

func TestAResultPostedTwiceMovesTheRunOnOnce(t *testing.T) {
	d, run := loopDB(t, standardLoop)
	step(t, d, run, 0, 0, "Succeeded", nil)
	var id string
	d.QueryRow(`SELECT Id FROM RunRecords WHERE ParentRunId=$1 AND State='Queued'`, run).Scan(&id)
	d.Exec(upsertRunOutput, id, "next.done", "false", nowStr())
	d.Exec(`UPDATE RunRecords SET State='Succeeded' WHERE Id=$1`, id)
	advanceSegments(d, id, "Succeeded")
	advanceSegments(d, id, "Succeeded")
	var queued int
	d.QueryRow(`SELECT COUNT(*) FROM RunRecords WHERE ParentRunId=$1 AND State='Queued'`, run).Scan(&queued)
	if queued != 1 {
		t.Fatalf("%d queued runs, want 1", queued)
	}
}

func TestParseRefusesBadLoops(t *testing.T) {
	cases := map[string]string{
		"breakWhen is required": `{"name":"x","from":2,"to":3}`,
		"must lie in":           `{"name":"x","from":4,"to":9,"breakWhen":{"left":"${param.a}","op":"isEmpty"}}`,
		"finallyFrom 2":         `{"name":"x","from":2,"to":3,"finallyFrom":2,"breakWhen":{"left":"${param.a}","op":"isEmpty"}}`,
		"unknown field":         `{"name":"x","from":2,"to":3,"breakWhen":{"left":"${param.a}","op":"isEmpty"},"repeat":true}`,
		"maxIterations":         `{"name":"x","from":2,"to":3,"maxIterations":"0","breakWhen":{"left":"${param.a}","op":"isEmpty"}}`,
		"onError":               `{"name":"x","from":2,"to":3,"onError":"skip","breakWhen":{"left":"${param.a}","op":"isEmpty"}}`,
		"reads ${param.<name>}": `{"name":"x","from":2,"to":3,"breakWhen":{"left":"${next.done}","op":"isEmpty"}}`,
		"overlap":               `{"name":"x","from":2,"to":3,"breakWhen":{"left":"${param.a}","op":"isEmpty"}},{"name":"y","from":3,"to":4,"breakWhen":{"left":"${param.a}","op":"isEmpty"}}`,
		"name is required":      `{"from":2,"to":3,"breakWhen":{"left":"${param.a}","op":"isEmpty"}}`,
	}
	for want, loop := range cases {
		if _, err := parseSegmentedScript([]byte(loopScript(loop))); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v", want, err)
		}
	}
}

// Segments named instead of numbered, and an item per pass: the run view lists what each pass
// worked on and why it failed; the last pass, which found nothing, is not listed.
func TestLoopPassListWithItemAndSegmentNames(t *testing.T) {
	d, run := loopDB(t, `{"name":"items","from":"Next item","to":"record","checkAfter":"Next item",
	 "finallyFrom":"Record","item":"invoice ${param.next.Id}",
	 "breakWhen":{"left":"${param.next.done}","op":"equals","right":"true"}}`)
	step(t, d, run, 0, 0, "Succeeded", nil)
	step(t, d, run, 1, 1, "Succeeded", item("A"))
	step(t, d, run, 2, 1, "Succeeded", nil)
	step(t, d, run, 3, 1, "Succeeded", nil)
	step(t, d, run, 1, 2, "Succeeded", item("B"))
	step(t, d, run, 2, 2, "Failed", nil)
	step(t, d, run, 3, 2, "Succeeded", nil)
	step(t, d, run, 1, 3, "Succeeded", done)
	step(t, d, run, 4, 0, "Succeeded", nil)

	sum := loopSummaries(d, run, loadSegmentedScript(d, "lp", "1.0.0"))[0]
	if sum.From != 2 || sum.To != 4 || len(sum.PassList) != 2 {
		t.Fatalf("summary %+v", sum)
	}
	if p := sum.PassList[0]; p.Pass != 1 || p.Item != "invoice A" || p.Error != "" {
		t.Fatalf("pass 1 %+v", p)
	}
	if p := sum.PassList[1]; p.Pass != 2 || p.Item != "invoice B" || !strings.Contains(p.Error, "no such invoice") {
		t.Fatalf("pass 2 %+v", p)
	}
	var failed int
	for _, r := range segmentRuns(d, run) {
		if r.State == "FAILED" {
			failed++
			if r.Error != "no such invoice" {
				t.Fatalf("segment run error %q", r.Error)
			}
		}
	}
	if failed != 1 {
		t.Fatalf("%d failed segment runs", failed)
	}
}

// Two loops in one script with a segment between them: each loop counts its own passes and
// failures, and the segments outside them run once.
func TestTwoLoopsWithASegmentBetween(t *testing.T) {
	d, run := loopDBFor(t, `{"id":"lp","name":"Loop","version":"1.0.0",
 "loops":[
  {"name":"invoices","from":2,"to":3,"breakWhen":{"left":"${param.next.done}","op":"equals","right":"true"}},
  {"name":"vendors","from":"Next vendor","to":"Mail vendor","breakWhen":{"left":"${param.vendor.done}","op":"equals","right":"true"}}],
 "segments":[
 {"name":"Start","runtime":"terminal","steps":[{}]},
 {"name":"Next invoice","runtime":"terminal","steps":[{}]},
 {"name":"Work invoice","runtime":"browser","steps":[{}]},
 {"name":"Between","runtime":"desktop","steps":[{}]},
 {"name":"Next vendor","runtime":"terminal","steps":[{}]},
 {"name":"Mail vendor","runtime":"browser","steps":[{}]},
 {"name":"End","runtime":"terminal","steps":[{}]}]}`)
	vendor := func(id string) map[string]string { return map[string]string{"vendor.done": "false", "vendor.Id": id} }

	step(t, d, run, 0, 0, "Succeeded", nil)
	step(t, d, run, 1, 1, "Succeeded", item("A"))
	step(t, d, run, 2, 1, "Succeeded", nil)
	step(t, d, run, 1, 2, "Succeeded", item("B"))
	step(t, d, run, 2, 2, "Succeeded", nil)
	step(t, d, run, 1, 3, "Succeeded", done)
	step(t, d, run, 3, 0, "Succeeded", nil) // between the loops, once
	if p := step(t, d, run, 4, 1, "Succeeded", vendor("V1")); p["loop.index"] != "1" {
		t.Fatalf("the second loop starts at pass 1, got %v", p["loop.index"])
	}
	step(t, d, run, 5, 1, "Failed", nil) // no finally part: the next pass starts
	if p := step(t, d, run, 4, 2, "Succeeded", vendor("V2")); p["loop.index"] != "2" || p["loop.failed"] != "false" {
		t.Fatalf("pass 2 of vendors got %v", p)
	}
	step(t, d, run, 5, 2, "Succeeded", nil)
	step(t, d, run, 4, 3, "Succeeded", map[string]string{"vendor.done": "true"})
	step(t, d, run, 6, 0, "Succeeded", nil)

	if state, msg := parentState(d, run); state != "Succeeded" {
		t.Fatalf("parent %s %s", state, msg)
	}
	sum := loopSummaries(d, run, loadSegmentedScript(d, "lp", "1.0.0"))
	if sum[0].Passes != 3 || sum[0].FailedPasses != 0 || sum[0].State != "ENDED" ||
		sum[1].Passes != 3 || sum[1].FailedPasses != 1 || sum[1].State != "ENDED" {
		t.Fatalf("summaries %+v", sum)
	}
	if sum[1].From != 5 || sum[1].To != 6 {
		t.Fatalf("vendors by name resolved to %d..%d", sum[1].From, sum[1].To)
	}
}

func TestLoopSegmentNamesAndItemAreChecked(t *testing.T) {
	for _, tc := range []struct{ loop, want string }{
		{`{"name":"a","from":"Nope","to":4,"breakWhen":{"left":"${param.x}","op":"isEmpty"}}`, "no segment is named"},
		{`{"name":"a","from":2,"to":4,"item":"${next.Id}","breakWhen":{"left":"${param.x}","op":"isEmpty"}}`, "item reads"},
	} {
		if _, err := parseSegmentedScript([]byte(loopScript(tc.loop))); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: got %v, want %q", tc.loop, err, tc.want)
		}
	}
}

// A segment with a when inside a loop is checked in every pass. Skipping one in the middle goes on
// to the next segment of the pass; skipping the last one (to) starts the next pass.
func TestWhenInsideALoopIsCheckedEveryPass(t *testing.T) {
	d, run := loopDBFor(t, `{"id":"lp","name":"Loop","version":"1.0.0",
 "loops":[{"name":"items","from":2,"to":4,"breakWhen":{"left":"${param.next.done}","op":"equals","right":"true"}}],
 "segments":[
 {"name":"Start","runtime":"terminal","steps":[{}]},
 {"name":"Next","runtime":"terminal","steps":[{}]},
 {"name":"Big only","runtime":"browser","when":{"left":"${param.next.kind}","op":"equals","right":"big"},"steps":[{}]},
 {"name":"Small only","runtime":"desktop","when":{"left":"${param.next.kind}","op":"equals","right":"small"},"steps":[{}]},
 {"name":"End","runtime":"terminal","steps":[{}]}]}`)
	kind := func(k string) map[string]string { return map[string]string{"next.done": "false", "next.kind": k} }

	step(t, d, run, 0, 0, "Succeeded", nil)
	step(t, d, run, 1, 1, "Succeeded", kind("big"))
	step(t, d, run, 2, 1, "Succeeded", nil) // "Small only" (the loop's last segment) is skipped
	step(t, d, run, 1, 2, "Succeeded", kind("small"))
	step(t, d, run, 3, 2, "Succeeded", nil) // "Big only" is skipped
	step(t, d, run, 1, 3, "Succeeded", kind("big"))
	step(t, d, run, 2, 3, "Succeeded", nil)
	step(t, d, run, 1, 4, "Succeeded", done)
	step(t, d, run, 4, 0, "Succeeded", nil)

	if state, msg := parentState(d, run); state != "Succeeded" {
		t.Fatalf("parent %s %s", state, msg)
	}
	sum := loopSummaries(d, run, loadSegmentedScript(d, "lp", "1.0.0"))
	if sum[0].Passes != 4 || sum[0].FailedPasses != 0 || sum[0].State != "ENDED" {
		t.Fatalf("summary %+v", sum[0])
	}
	var skipped int
	if err := d.QueryRow(`SELECT COUNT(*) FROM JournalEntries WHERE RunId=$1 AND EventType='SEGMENT_SKIPPED'`, run).Scan(&skipped); err != nil {
		t.Fatal(err)
	}
	if skipped != 3 {
		t.Fatalf("want 3 SEGMENT_SKIPPED entries (one per pass with an item), got %d", skipped)
	}
}
