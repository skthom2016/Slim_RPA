package handlers

import (
	"database/sql"
	"strings"
	"testing"

	"tracto/orchestrator/internal/db/dbtest"
)

func TestSegmentConditionEvaluate(t *testing.T) {
	params := map[string]string{"role.value": "Manager", "count": "12", "blank": "  "}
	cases := []struct {
		c    SegmentCondition
		want bool
	}{
		{SegmentCondition{"left": "${param.role.value}", "op": "equals", "right": "Manager"}, true},
		{SegmentCondition{"left": "${param.role.value}", "op": "equals", "right": "manager"}, false},
		{SegmentCondition{"left": "${param.role.value}", "op": "equals", "right": "manager", "ignoreCase": "true"}, true},
		{SegmentCondition{"left": "${param.role.value}", "op": "notEquals", "right": "Developer"}, true},
		{SegmentCondition{"left": "${param.role.value}", "op": "contains", "right": "nag"}, true},
		{SegmentCondition{"left": "${param.role.value}", "op": "startsWith", "right": "Man"}, true},
		{SegmentCondition{"left": "${param.role.value}", "op": "endsWith", "right": "er"}, true},
		{SegmentCondition{"left": "${param.blank}", "op": "isEmpty"}, true},
		{SegmentCondition{"left": "${param.role.value}", "op": "notEmpty"}, true},
		{SegmentCondition{"left": "${param.count}", "op": "gt", "right": "9"}, true},
		{SegmentCondition{"left": "${param.count}", "op": "lte", "right": "11.5"}, false},
		{SegmentCondition{"left": "Role: ${param.role.value}", "op": "equals", "right": "Role: Manager"}, true},
	}
	for _, tc := range cases {
		got, _, err := tc.c.evaluate(params)
		if err != nil || got != tc.want {
			t.Errorf("%+v: got %v, %v; want %v", tc.c, got, err, tc.want)
		}
	}
}

func TestSegmentConditionErrors(t *testing.T) {
	params := map[string]string{"role.value": "Manager"}
	if _, _, err := (SegmentCondition{"left": "${param.rol.value}", "op": "equals", "right": "x"}).evaluate(params); err == nil ||
		!strings.Contains(err.Error(), "${param.rol.value}") {
		t.Errorf("a name that is not set must fail and be named, got %v", err)
	}
	if _, _, err := (SegmentCondition{"left": "${param.role.value}", "op": "gt", "right": "3"}).evaluate(params); err == nil {
		t.Error("gt on text must fail")
	}
	for _, c := range []SegmentCondition{
		{"left": "x", "op": ""},
		{"left": "x", "op": "is", "right": "y"},
		{"left": "", "op": "equals", "right": "y"},
		{"left": "x", "op": "equals"},
		{"left": "x", "op": "equals", "right": "y", "ignoreCase": "yes"},
		{"left": "${env:GP100_X}", "op": "equals", "right": "y"},
		{"left": "${role.value}", "op": "equals", "right": "y"},
	} {
		if err := c.check(); err == nil {
			t.Errorf("%+v must be refused", c)
		}
	}
	if err := (SegmentCondition{"left": "${param.x}", "op": "isEmpty"}).check(); err != nil {
		t.Errorf("isEmpty needs no right: %v", err)
	}
}

func TestParseRefusesBadWhen(t *testing.T) {
	raw := `{"id":"w","version":"1.0.0","segments":[{"runtime":"desktop","when":{"left":"a","op":"is","right":"b"},"steps":[{}]}]}`
	if _, err := parseSegmentedScript([]byte(raw)); err == nil || !strings.Contains(err.Error(), "segment 1") {
		t.Fatalf("want a segment 1 error, got %v", err)
	}
}

const roleScript = `{"id":"role","name":"Role","version":"1.0.0","params":{"role":"Manager"},"segments":[
 {"name":"Read","runtime":"desktop","steps":[{}]},
 {"name":"Manager files","runtime":"terminal","when":{"left":"${param.role}","op":"equals","right":"Manager"},"steps":[{}]},
 {"name":"Developer email","runtime":"browser","when":{"left":"${param.role}","op":"equals","right":"Developer"},"steps":[{}]},
 {"name":"Record","runtime":"desktop","steps":[{}]}]}`

func roleDB(t *testing.T) (*sql.DB, *segmentedScript) {
	t.Helper()
	d := dbtest.Open(t)
	s, err := parseSegmentedScript([]byte(roleScript))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO ArtifactContents(ArtifactId,Version,Payload) VALUES('role','1.0.0',$1)`, []byte(roleScript)); err != nil {
		t.Fatal(err)
	}
	return d, s
}

// finishChild marks the parent's queued segment run as succeeded and advances the parent.
func finishChild(t *testing.T, d *sql.DB, parentID string, wantIndex int) {
	t.Helper()
	var id string
	var idx int
	if err := d.QueryRow(`SELECT Id,SegmentIndex FROM RunRecords WHERE ParentRunId=$1 AND State='Queued'`, parentID).Scan(&id, &idx); err != nil {
		t.Fatalf("no queued segment: %v", err)
	}
	if idx != wantIndex {
		t.Fatalf("queued segment %d, want %d", idx+1, wantIndex+1)
	}
	d.Exec(`UPDATE RunRecords SET State='Succeeded' WHERE Id=$1`, id)
	advanceSegments(d, id, "Succeeded")
}

func states(d *sql.DB, parentID string) (string, []string) {
	var parent string
	d.QueryRow(`SELECT State FROM RunRecords WHERE Id=$1`, parentID).Scan(&parent)
	var list []string
	for _, s := range segmentStatuses(d, parentID, "role", "1.0.0") {
		list = append(list, s.State)
	}
	return parent, list
}

func TestSegmentedRunSkipsSegmentsWhoseConditionFails(t *testing.T) {
	d, s := roleDB(t)
	runID, err := startSegmentedRun(d, s, runSpec{})
	if err != nil {
		t.Fatal(err)
	}
	finishChild(t, d, runID, 0)
	finishChild(t, d, runID, 1) // Manager files: role is Manager
	finishChild(t, d, runID, 3) // Developer email skipped
	parent, segs := states(d, runID)
	if parent != "Succeeded" || strings.Join(segs, ",") != "SUCCEEDED,SUCCEEDED,SKIPPED,SUCCEEDED" {
		t.Fatalf("parent %s, segments %v", parent, segs)
	}
}

func TestSegmentedRunTakesTheOtherBranchForAnotherRole(t *testing.T) {
	d, s := roleDB(t)
	runID, err := startSegmentedRun(d, s, runSpec{Params: map[string]string{"role": "Developer"}})
	if err != nil {
		t.Fatal(err)
	}
	finishChild(t, d, runID, 0)
	finishChild(t, d, runID, 2)
	finishChild(t, d, runID, 3)
	parent, segs := states(d, runID)
	if parent != "Succeeded" || strings.Join(segs, ",") != "SUCCEEDED,SKIPPED,SUCCEEDED,SUCCEEDED" {
		t.Fatalf("parent %s, segments %v", parent, segs)
	}
}

func TestSegmentedRunSucceedsWhenTheLastSegmentsAreSkipped(t *testing.T) {
	d := dbtest.Open(t)
	raw := `{"id":"tail","version":"1.0.0","params":{"go":"no"},"segments":[
	 {"runtime":"desktop","steps":[{}]},
	 {"runtime":"desktop","when":{"left":"${param.go}","op":"equals","right":"yes"},"steps":[{}]}]}`
	d.Exec(`INSERT INTO ArtifactContents(ArtifactId,Version,Payload) VALUES('tail','1.0.0',$1)`, []byte(raw))
	s, _ := parseSegmentedScript([]byte(raw))
	runID, err := startSegmentedRun(d, s, runSpec{})
	if err != nil {
		t.Fatal(err)
	}
	finishChild(t, d, runID, 0)
	var parent string
	d.QueryRow(`SELECT State FROM RunRecords WHERE Id=$1`, runID).Scan(&parent)
	if parent != "Succeeded" {
		t.Fatalf("parent %s, want Succeeded", parent)
	}
}

func TestSegmentedRunFailsWhenTheConditionReadsAMissingValue(t *testing.T) {
	d := dbtest.Open(t)
	raw := `{"id":"miss","version":"1.0.0","segments":[
	 {"runtime":"desktop","when":{"left":"${param.role.value}","op":"equals","right":"Manager"},"steps":[{}]}]}`
	d.Exec(`INSERT INTO ArtifactContents(ArtifactId,Version,Payload) VALUES('miss','1.0.0',$1)`, []byte(raw))
	s, _ := parseSegmentedScript([]byte(raw))
	runID, err := startSegmentedRun(d, s, runSpec{})
	if err != nil {
		t.Fatal(err)
	}
	var parent, msg string
	d.QueryRow(`SELECT State FROM RunRecords WHERE Id=$1`, runID).Scan(&parent)
	d.QueryRow(`SELECT ErrorMessage FROM FinalResultRecords WHERE RunId=$1`, runID).Scan(&msg)
	if parent != "Failed" || !strings.Contains(msg, "${param.role.value}") {
		t.Fatalf("parent %s, message %q", parent, msg)
	}
}

func TestSegmentConditionMatchAnyAndAll(t *testing.T) {
	params := map[string]string{"role": "Lead", "region": "EU"}
	any := SegmentCondition{"match": "any", "left": "${param.role}", "op": "equals", "right": "Manager",
		"left2": "${param.role}", "op2": "equals", "right2": "Lead"}
	if ok, account, err := any.evaluate(params); err != nil || !ok || !strings.HasPrefix(account, "any:") {
		t.Fatalf("any: %v %q %v", ok, account, err)
	}
	all := SegmentCondition{"left": "${param.role}", "op": "equals", "right": "Lead",
		"left2": "${param.region}", "op2": "equals", "right2": "US"}
	if ok, _, err := all.evaluate(params); err != nil || ok {
		t.Fatalf("all must be false: %v %v", ok, err)
	}
	if err := (SegmentCondition{"left": "a", "op": "equals", "right": "a", "left2": "b", "op2": "is", "right2": "c"}).check(); err == nil ||
		!strings.Contains(err.Error(), "op2") {
		t.Fatalf("a bad op2 must be refused and named, got %v", err)
	}
	if err := (SegmentCondition{"left": "a", "op": "equals", "right": "a", "match": "either"}).check(); err == nil {
		t.Fatal("match must be all or any")
	}
	if err := (SegmentCondition{"left": "a", "op": "equals", "right": "a", "colour": "x"}).check(); err == nil {
		t.Fatal("unknown keys are refused")
	}
}
