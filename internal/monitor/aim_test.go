package monitor

import (
	"encoding/json"
	"strings"
	"testing"
)

// The aim loop records nothing while a newly tuned signal settles, and the
// UI iterates readings unconditionally, so an empty session must still
// encode them as an array.
func TestAimSnapshotEncodesNoReadingsAsEmptyArray(t *testing.T) {
	m := &Monitor{aim: &aimSession{state: AimState{Readings: []AimReading{}}}}
	b, err := json.Marshal(m.Aim())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"readings":[]`) {
		t.Fatalf("readings not encoded as an empty array: %s", b)
	}
}
