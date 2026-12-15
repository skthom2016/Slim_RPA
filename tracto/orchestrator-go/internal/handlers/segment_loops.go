package handlers

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A segment loop runs a range of segments again and again, one pass per item, until its break
// condition holds. It is written at the top of a segmented script:
//
//	"loops": [ { "name": "invoices", "from": 2, "to": 5,
//	             "breakWhen": { "left": "${param.next.done}", "op": "equals", "right": "true" },
//	             "checkAfter": 2, "finallyFrom": 5, "onError": "continue", "maxIterations": "20000" } ]
//
// from, to, checkAfter and finallyFrom name a segment, by its number counted from 1 or by its
// name. item (optional) is text such as "${param.next.Id}" recorded for each pass, so the run
// view can say what each pass worked on. The break condition is checked after
// the checkAfter segment succeeds (default: from). A failed segment ends only its pass unless
// onError is stop: the segments from finallyFrom to the end of the loop run, then the next pass.
// Every pass starts with the values stored inside the loop in the last pass removed, and with
// ${param.loop.index}, ${param.loop.failed} and ${param.loop.error} set.

const (
	defaultMaxIterations = 100_000
	maxMaxIterations     = 10_000_000
)

// SegmentLoop is one loop as the script writes it, with its segments counted from 0 after parsing.
type SegmentLoop struct {
	Name          string
	From, To      int // first and last segment of the loop, from 0
	BreakWhen     SegmentCondition
	CheckAfter    int // the segment after which BreakWhen is checked, from 0
	FinallyFrom   int // -1 when there is no finally part
	StopOnError   bool
	MaxIterations int
	Timeout       time.Duration // 0 for none
	Item          string        // shown for each pass, e.g. ${param.next.Id}; "" for none
}

// passInfo is what the run view shows for one pass: the item it worked on and why it failed.
type passInfo struct {
	Pass  int    `json:"pass"`
	Item  string `json:"item,omitempty"`
	Error string `json:"error,omitempty"`
}

// maxPassInfo caps the passes kept for the run view; the counts cover all passes.
const maxPassInfo = 500

// loopRun is a loop's progress in one run, kept with the parent run.
type loopRun struct {
	Pass         int      `json:"pass"`
	PassFailed   bool     `json:"passFailed"`
	FailedPasses int      `json:"failedPasses"`
	StartedAt    string   `json:"startedAt"`
	Ended        bool     `json:"ended"`
	OutputNames  []string   `json:"outputNames,omitempty"` // stored inside the loop in this pass
	PassList     []passInfo `json:"passList,omitempty"`    // the latest passes, for the run view
}

// current is the pass being run in the run view's list, added when the pass starts.
func (st *loopRun) current() *passInfo {
	if n := len(st.PassList); n > 0 && st.PassList[n-1].Pass == st.Pass {
		return &st.PassList[n-1]
	}
	st.PassList = append(st.PassList, passInfo{Pass: st.Pass})
	if len(st.PassList) > maxPassInfo {
		st.PassList = st.PassList[len(st.PassList)-maxPassInfo:]
	}
	return &st.PassList[len(st.PassList)-1]
}

// segmentRef reads a segment named by its number counted from 1 or by its name, and returns the
// number. ok is false when the field is not there.
func segmentRef(raw json.RawMessage, names []string) (int, bool, error) {
	n, ok, err := number(raw)
	if err == nil || !ok {
		return n, ok, err
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return 0, true, err
	}
	s = strings.TrimSpace(s)
	found := 0
	for i, name := range names {
		if strings.EqualFold(strings.TrimSpace(name), s) {
			if found != 0 {
				return 0, true, fmt.Errorf("two segments are named %q; use the segment number", s)
			}
			found = i + 1
		}
	}
	if found == 0 {
		return 0, true, fmt.Errorf("no segment is named %q", s)
	}
	return found, true, nil
}

// number reads a whole number written as a JSON number or a string.
func number(raw json.RawMessage) (int, bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false, nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		s = strings.TrimSpace(s)
		if s == "" {
			return 0, false, nil
		}
		n, err := strconv.Atoi(s)
		return n, true, err
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err != nil {
		return 0, true, err
	}
	if f != float64(int(f)) {
		return 0, true, fmt.Errorf("not a whole number")
	}
	return int(f), true, nil
}

var loopFields = map[string]bool{
	"name": true, "from": true, "to": true, "breakWhen": true, "checkAfter": true,
	"finallyFrom": true, "onError": true, "maxIterations": true, "timeoutMinutes": true, "item": true,
}

// parseLoops reads and checks the script's loops, so a bad one is refused when it is published.
func parseLoops(raw json.RawMessage, names []string) ([]SegmentLoop, error) {
	segments := len(names)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var list []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("loops must be a list: %v", err)
	}
	loops := make([]SegmentLoop, 0, len(list))
	for i, m := range list {
		where := fmt.Sprintf("loop %d", i+1)
		for k := range m {
			if !loopFields[k] {
				return nil, fmt.Errorf("%s: unknown field %q (name, from, to, breakWhen, checkAfter, finallyFrom, onError, maxIterations, timeoutMinutes, item)", where, k)
			}
		}
		var l SegmentLoop
		json.Unmarshal(m["name"], &l.Name)
		l.Name = strings.TrimSpace(l.Name)
		if l.Name == "" {
			return nil, fmt.Errorf("%s: name is required", where)
		}
		where = fmt.Sprintf("loop %d (%s)", i+1, l.Name)

		from, okFrom, errFrom := segmentRef(m["from"], names)
		to, okTo, errTo := segmentRef(m["to"], names)
		if !okFrom || !okTo {
			return nil, fmt.Errorf("%s: from and to are required (a segment number counted from 1, or a segment name)", where)
		}
		if errFrom != nil {
			return nil, fmt.Errorf("%s: from: %v", where, errFrom)
		}
		if errTo != nil {
			return nil, fmt.Errorf("%s: to: %v", where, errTo)
		}
		if from < 1 || to > segments || from > to {
			return nil, fmt.Errorf("%s: from %d and to %d must lie in 1..%d with from <= to", where, from, to, segments)
		}
		l.From, l.To = from-1, to-1

		if len(m["breakWhen"]) == 0 || string(m["breakWhen"]) == "null" {
			return nil, fmt.Errorf("%s: breakWhen is required; a loop needs a way out", where)
		}
		if err := json.Unmarshal(m["breakWhen"], &l.BreakWhen); err != nil {
			return nil, fmt.Errorf("%s: breakWhen: %v", where, err)
		}
		if err := l.BreakWhen.check(); err != nil {
			return nil, fmt.Errorf("%s: %s", where, strings.Replace(err.Error(), "when:", "breakWhen:", 1))
		}

		l.CheckAfter = l.From
		if n, ok, err := segmentRef(m["checkAfter"], names); err != nil {
			return nil, fmt.Errorf("%s: checkAfter: %v", where, err)
		} else if ok {
			if n < from || n > to {
				return nil, fmt.Errorf("%s: checkAfter %d must be a segment of the loop (%d..%d)", where, n, from, to)
			}
			l.CheckAfter = n - 1
		}

		l.FinallyFrom = -1
		if n, ok, err := segmentRef(m["finallyFrom"], names); err != nil {
			return nil, fmt.Errorf("%s: finallyFrom: %v", where, err)
		} else if ok {
			if n <= from || n > to {
				return nil, fmt.Errorf("%s: finallyFrom %d must be a segment of the loop after its first (%d..%d)", where, n, from+1, to)
			}
			l.FinallyFrom = n - 1
		}

		var onError string
		json.Unmarshal(m["onError"], &onError)
		switch strings.TrimSpace(onError) {
		case "", "continue":
		case "stop":
			l.StopOnError = true
		default:
			return nil, fmt.Errorf("%s: onError must be continue (the default) or stop", where)
		}

		l.MaxIterations = defaultMaxIterations
		if n, ok, err := number(m["maxIterations"]); err != nil || (ok && (n < 1 || n > maxMaxIterations)) {
			return nil, fmt.Errorf("%s: maxIterations must be a whole number from 1 to %d", where, maxMaxIterations)
		} else if ok {
			l.MaxIterations = n
		}

		if raw := m["timeoutMinutes"]; len(raw) > 0 && string(raw) != "null" {
			var s string
			var f float64
			if json.Unmarshal(raw, &s) == nil {
				var err error
				if f, err = strconv.ParseFloat(strings.TrimSpace(s), 64); err != nil {
					f = -1
				}
			} else if json.Unmarshal(raw, &f) != nil {
				f = -1
			}
			if f <= 0 {
				return nil, fmt.Errorf("%s: timeoutMinutes must be a number above 0", where)
			}
			l.Timeout = time.Duration(f * float64(time.Minute))
		}

		if raw := m["item"]; len(raw) > 0 && string(raw) != "null" {
			if json.Unmarshal(raw, &l.Item) != nil {
				return nil, fmt.Errorf("%s: item must be text such as ${param.next.Id}", where)
			}
			for _, ref := range conditionRef.FindAllString(l.Item, -1) {
				if !strings.HasPrefix(strings.TrimSpace(ref[2:len(ref)-1]), "param.") {
					return nil, fmt.Errorf("%s: item reads %s; it reads ${param.<name>} only", where, ref)
				}
			}
		}
		loops = append(loops, l)
	}

	sorted := append([]SegmentLoop(nil), loops...)
	sort.Slice(sorted, func(a, b int) bool { return sorted[a].From < sorted[b].From })
	for i := 1; i < len(sorted); i++ {
		if sorted[i].From <= sorted[i-1].To {
			return nil, fmt.Errorf("loops %q and %q overlap; loops may not overlap or nest", sorted[i-1].Name, sorted[i].Name)
		}
	}
	return loops, nil
}

// loopAt returns the loop that holds segment i, or -1 and nil.
func (s *segmentedScript) loopAt(i int) (int, *SegmentLoop) {
	for n := range s.Loops {
		if i >= s.Loops[n].From && i <= s.Loops[n].To {
			return n, &s.Loops[n]
		}
	}
	return -1, nil
}

func loadLoopState(db *sql.DB, parentID string) map[int]*loopRun {
	state := map[int]*loopRun{}
	var raw sql.NullString
	db.QueryRow(`SELECT LoopStateJson FROM RunRecords WHERE Id=$1`, parentID).Scan(&raw)
	if raw.Valid && raw.String != "" {
		json.Unmarshal([]byte(raw.String), &state)
	}
	return state
}

func saveLoopState(db *sql.DB, parentID string, state map[int]*loopRun) {
	b, _ := json.Marshal(state)
	db.Exec(`UPDATE RunRecords SET LoopStateJson=$1 WHERE Id=$2`, string(b), parentID)
}

func setParentOutput(db *sql.DB, parentID, name, value string) {
	db.Exec(upsertRunOutput, parentID, name, value, nowStr())
}

// startPass begins the next pass of loop n: it checks the limits, removes what the last pass
// stored and sets the loop variables. It returns false when the run was ended instead.
func startPass(db *sql.DB, parentID string, l *SegmentLoop, st *loopRun) bool {
	now := time.Now().UTC()
	if st.StartedAt == "" {
		st.StartedAt = now.Format(time.RFC3339Nano)
	}
	if st.Pass >= l.MaxIterations {
		finishParent(db, parentID, "Failed", fmt.Sprintf(
			"LOOP_LIMIT: loop %q ran %d passes (maxIterations) without its breakWhen holding", l.Name, st.Pass))
		return false
	}
	if l.Timeout > 0 {
		if started, err := time.Parse(time.RFC3339Nano, st.StartedAt); err == nil && now.Sub(started) > l.Timeout {
			finishParent(db, parentID, "Failed", fmt.Sprintf(
				"LOOP_TIMEOUT: loop %q ran longer than its timeoutMinutes, %d passes", l.Name, st.Pass))
			return false
		}
	}
	for _, name := range st.OutputNames {
		db.Exec(`DELETE FROM RunOutputs WHERE RunId=$1 AND Name=$2`, parentID, name)
	}
	st.OutputNames = nil
	st.Pass++
	st.PassFailed = false
	st.current()
	setParentOutput(db, parentID, "loop.index", strconv.Itoa(st.Pass))
	setParentOutput(db, parentID, "loop.failed", "false")
	setParentOutput(db, parentID, "loop.error", "")
	journalParent(db, parentID, "LOOP_PASS_STARTED", map[string]any{"loop": l.Name, "pass": st.Pass})
	return true
}

// runParams is what the next segment sees: the parent params plus every output collected so far.
func runParams(db *sql.DB, parentID string) map[string]string {
	params := map[string]string{}
	var paramsJSON sql.NullString
	db.QueryRow(`SELECT ParamsJson FROM RunRecords WHERE Id=$1`, parentID).Scan(&paramsJSON)
	if paramsJSON.Valid {
		json.Unmarshal([]byte(paramsJSON.String), &params)
	}
	maps.Copy(params, loadOutputs(db, parentID))
	return params
}

// loopSummary describes one loop of a parent run for GET /jobs/{runId}.
type loopSummary struct {
	Name         string `json:"name"`
	From         int    `json:"from"`
	To           int    `json:"to"`
	Passes       int    `json:"passes"`
	FailedPasses int        `json:"failedPasses"`
	State        string     `json:"state"`
	Item         string     `json:"item,omitempty"`
	PassList     []passInfo `json:"passList,omitempty"`
}

// recordItem keeps the loop's item text for the current pass, with every ${param.x} filled in;
// a name that is not set is left empty.
func recordItem(db *sql.DB, parentID string, l *SegmentLoop, st *loopRun) {
	if l.Item == "" {
		return
	}
	params := runParams(db, parentID)
	st.current().Item = conditionRef.ReplaceAllStringFunc(l.Item, func(ref string) string {
		return params[strings.TrimPrefix(strings.TrimSpace(ref[2:len(ref)-1]), "param.")]
	})
}

func loopSummaries(db *sql.DB, parentID string, s *segmentedScript) []loopSummary {
	if s == nil || len(s.Loops) == 0 {
		return nil
	}
	state := loadLoopState(db, parentID)
	list := make([]loopSummary, len(s.Loops))
	for i, l := range s.Loops {
		sum := loopSummary{Name: l.Name, From: l.From + 1, To: l.To + 1, State: "PENDING", Item: l.Item}
		if st := state[i]; st != nil {
			sum.Passes, sum.FailedPasses, sum.PassList = st.Pass, st.FailedPasses, st.PassList
			sum.State = "RUNNING"
			if st.Ended {
				sum.State = "ENDED"
			}
		}
		list[i] = sum
	}
	return list
}

// segmentRun is one run of one segment, in a pass of a loop or outside one (pass 0).
type segmentRun struct {
	Index int    `json:"index"`
	Pass  int    `json:"pass"`
	RunId string `json:"runId"`
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

// segmentRuns lists the parent's segment runs, oldest first, keeping the latest 500.
func segmentRuns(db *sql.DB, parentID string) []segmentRun {
	rows, err := db.Query(`SELECT * FROM (SELECT r.SegmentIndex,r.SegmentPass,r.Id,r.State,r.CreatedAt,
	        COALESCE(f.ErrorMessage,'') FROM RunRecords r LEFT JOIN FinalResultRecords f ON f.RunId=r.Id
	    WHERE r.ParentRunId=$1 ORDER BY r.CreatedAt DESC LIMIT 500) x ORDER BY CreatedAt`, parentID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var list []segmentRun
	for rows.Next() {
		var r segmentRun
		var idx sql.NullInt64
		var created any
		if rows.Scan(&idx, &r.Pass, &r.RunId, &r.State, &created, &r.Error) == nil {
			r.Index = int(idx.Int64)
			r.State = strings.ToUpper(r.State)
			list = append(list, r)
		}
	}
	return list
}
