package app

import (
	"testing"
	"time"
)

func TestShouldAct(t *testing.T) {
	a := &App{}
	last := time.Now()

	if !a.shouldAct(last) {
		t.Fatal("expected true when no prior action")
	}

	a.lastAction.Store(last.Add(time.Minute).UnixNano())
	if a.shouldAct(last) {
		t.Fatal("expected false when action time is after last message")
	}

	a.lastAction.Store(last.Add(-time.Minute).UnixNano())
	if !a.shouldAct(last) {
		t.Fatal("expected true when action before last message")
	}
}
