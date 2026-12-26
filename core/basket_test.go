package core

import (
	"testing"
	"time"
)

func TestOverdue(t *testing.T) {
	now := time.Now()
	in := []Bundle{{ID: "today", When: now}, {ID: "29", When: now.Add(-29 * day)}, {ID: "31", When: now.Add(-31 * day)}, {ID: "no date"}, {ID: "future", When: now.Add(40 * day)}}
	if out := Overdue(in, now); len(out) != 1 || out[0].ID != "31" {
		t.Fatalf("%+v", out)
	}
}
