package handlers

import (
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// SegmentCondition is a segment's optional "when". The Orchestrator checks it just before it
// would queue the segment: when it holds the segment runs, otherwise it is skipped and the next
// segment is checked. The keys and operators are those of the runtimes' "if" step: left, op,
// right, then left2/op2/right2 ... up to 9 conditions, combined by match ("all", the default, or
// "any"), and ignoreCase for all of them.
//
//	"when": { "left": "${param.role.value}", "op": "equals", "right": "Manager", "ignoreCase": "true" }
type SegmentCondition map[string]string

const maxConditions = 9

var conditionOps = []string{
	"equals", "notEquals", "contains", "startsWith", "endsWith",
	"isEmpty", "notEmpty", "gt", "gte", "lt", "lte",
}

var conditionRef = regexp.MustCompile(`\$\{([^}]+)\}`)

func conditionNames(n int) (string, string, string) {
	if n == 1 {
		return "left", "op", "right"
	}
	return fmt.Sprintf("left%d", n), fmt.Sprintf("op%d", n), fmt.Sprintf("right%d", n)
}

// present reports whether condition n is written (condition 1 always is).
func (c SegmentCondition) present(n int) bool {
	l, o, _ := conditionNames(n)
	return n == 1 || c[l] != "" || c[o] != ""
}

// check reports what is wrong with a condition, so a bad one is refused when it is published.
func (c SegmentCondition) check() error {
	allowed := map[string]bool{"match": true, "ignoreCase": true}
	for n := 1; n <= maxConditions; n++ {
		l, o, r := conditionNames(n)
		allowed[l], allowed[o], allowed[r] = true, true, true
	}
	for k := range c {
		if !allowed[k] {
			return fmt.Errorf("when: unknown field %q (left, op, right, left2 ... right9, match, ignoreCase)", k)
		}
	}
	if m := strings.TrimSpace(c["match"]); m != "" && m != "all" && m != "any" {
		return fmt.Errorf("when: match must be all or any")
	}
	if ic := strings.TrimSpace(c["ignoreCase"]); ic != "" && ic != "true" && ic != "false" {
		return fmt.Errorf("when: ignoreCase must be true or false")
	}
	for n := 1; n <= maxConditions; n++ {
		if !c.present(n) {
			continue
		}
		l, o, r := conditionNames(n)
		op := strings.TrimSpace(c[o])
		known := false
		for _, x := range conditionOps {
			if x == op {
				known = true
			}
		}
		if !known {
			return fmt.Errorf("when: %s is %q; it must be one of %s", o, op, strings.Join(conditionOps, ", "))
		}
		if strings.TrimSpace(c[l]) == "" {
			return fmt.Errorf("when: %s is required", l)
		}
		if op != "isEmpty" && op != "notEmpty" && c[r] == "" {
			return fmt.Errorf("when: %s is required for %s", r, op)
		}
		for _, part := range []string{c[l], c[r]} {
			for _, m := range conditionRef.FindAllStringSubmatch(part, -1) {
				if !strings.HasPrefix(strings.TrimSpace(m[1]), "param.") {
					return fmt.Errorf("when: %s cannot be read here; a segment condition reads ${param.<name>} only", m[0])
				}
			}
		}
	}
	return nil
}

// resolveCondition replaces every ${param.x} with its value. A name that is not set is an error,
// so a misspelt name stops the run instead of quietly choosing a branch.
func resolveCondition(text string, params map[string]string, part string) (string, error) {
	var missing string
	out := conditionRef.ReplaceAllStringFunc(text, func(ref string) string {
		name := strings.TrimPrefix(strings.TrimSpace(ref[2:len(ref)-1]), "param.")
		v, ok := params[name]
		if !ok && missing == "" {
			missing = ref
		}
		return v
	})
	if missing != "" {
		return "", fmt.Errorf("%s of the condition reads %s, which is not set", part, missing)
	}
	return out, nil
}

// compare checks one resolved condition.
func compare(left, op, right string, ignoreCase bool) (bool, error) {
	l, r := left, right
	if ignoreCase {
		l, r = strings.ToLower(l), strings.ToLower(r)
	}
	switch op {
	case "equals":
		return l == r, nil
	case "notEquals":
		return l != r, nil
	case "contains":
		return strings.Contains(l, r), nil
	case "startsWith":
		return strings.HasPrefix(l, r), nil
	case "endsWith":
		return strings.HasSuffix(l, r), nil
	case "isEmpty":
		return strings.TrimSpace(left) == "", nil
	case "notEmpty":
		return strings.TrimSpace(left) != "", nil
	}
	a, errA := strconv.ParseFloat(strings.TrimSpace(left), 64)
	if errA != nil {
		return false, fmt.Errorf("%q is not a number", left)
	}
	b, errB := strconv.ParseFloat(strings.TrimSpace(right), 64)
	if errB != nil {
		return false, fmt.Errorf("%q is not a number", right)
	}
	switch op {
	case "gt":
		return a > b, nil
	case "gte":
		return a >= b, nil
	case "lt":
		return a < b, nil
	case "lte":
		return a <= b, nil
	}
	return false, fmt.Errorf("op %q is not known", op)
}

// evaluate says whether the condition holds for these params, with an account for the journal.
func (c SegmentCondition) evaluate(params map[string]string) (bool, string, error) {
	match := strings.TrimSpace(c["match"])
	if match == "" {
		match = "all"
	}
	ignoreCase := strings.TrimSpace(c["ignoreCase"]) == "true"
	var parts []string
	result := match == "all"
	for n := 1; n <= maxConditions; n++ {
		if !c.present(n) {
			continue
		}
		l, o, r := conditionNames(n)
		left, err := resolveCondition(c[l], params, l)
		if err != nil {
			return false, "", err
		}
		right, err := resolveCondition(c[r], params, r)
		if err != nil {
			return false, "", err
		}
		op := strings.TrimSpace(c[o])
		ok, err := compare(left, op, right, ignoreCase)
		if err != nil {
			return false, "", fmt.Errorf("%s: %v", l, err)
		}
		parts = append(parts, fmt.Sprintf("%q %s %q is %v", left, op, right, ok))
		if match == "all" {
			result = result && ok
		} else {
			result = result || ok
		}
	}
	account := strings.Join(parts, "; ")
	if len(parts) > 1 {
		account = match + ": " + account
	}
	return result, account, nil
}

// queueFrom queues the first segment from index start whose condition holds. Segments whose
// condition does not hold are recorded as skipped. Reaching the first segment of a loop starts a
// pass; passing its last segment goes back to its first. When no segment is left the parent
// succeeds; a condition that cannot be checked fails the parent. The error is for a queue that failed.
func queueFrom(db *sql.DB, parentID string, s *segmentedScript, start int) error {
	state := loadLoopState(db, parentID)
	for i := start; i < len(s.Segments); i++ {
		pass := 0
		if li, loop := s.loopAt(i); loop != nil {
			st := state[li]
			if st == nil {
				st = &loopRun{}
				state[li] = st
			}
			if i == loop.From {
				if !startPass(db, parentID, loop, st) {
					saveLoopState(db, parentID, state)
					return nil
				}
				saveLoopState(db, parentID, state)
			}
			pass = st.Pass
		}
		params := runParams(db, parentID)
		seg := s.Segments[i]
		if seg.When == nil {
			return queueSegment(db, parentID, s, i, pass, params)
		}
		ok, account, err := seg.When.evaluate(params)
		if err != nil {
			finishParent(db, parentID, "Failed",
				fmt.Sprintf("segment %d (%s): the condition could not be checked: %v", i+1, seg.Name, err))
			return nil
		}
		event := map[string]any{"segment": i + 1, "name": seg.Name, "condition": account}
		if pass > 0 {
			event["pass"] = pass
		}
		if ok {
			journalParent(db, parentID, "SEGMENT_CONDITION_MET", event)
			return queueSegment(db, parentID, s, i, pass, params)
		}
		var already int
		db.QueryRow(`SELECT COUNT(*) FROM JournalEntries WHERE RunId=$1 AND EventType='SEGMENT_SKIPPED'
		    AND Payload::jsonb->>'segment'=$2 AND COALESCE(Payload::jsonb->>'pass','0')=$3`,
			parentID, strconv.Itoa(i+1), strconv.Itoa(pass)).Scan(&already)
		if already == 0 {
			journalParent(db, parentID, "SEGMENT_SKIPPED", event)
		}
		// Skipping the last segment of a loop ends the pass: the next one starts at its first.
		if _, loop := s.loopAt(i); loop != nil && i == loop.To {
			i = loop.From - 1
		}
	}
	finishParent(db, parentID, "Succeeded", "")
	return nil
}

// skippedSegments returns the indexes (from 0) of the parent's skipped segments.
func skippedSegments(db *sql.DB, parentID string) map[int]bool {
	skipped := map[int]bool{}
	rows, err := db.Query(`SELECT Payload::jsonb->>'segment' FROM JournalEntries WHERE RunId=$1 AND EventType='SEGMENT_SKIPPED'`, parentID)
	if err != nil {
		return skipped
	}
	defer rows.Close()
	for rows.Next() {
		var n sql.NullString
		if rows.Scan(&n) == nil {
			if v, err := strconv.Atoi(n.String); err == nil {
				skipped[v-1] = true
			}
		}
	}
	return skipped
}
