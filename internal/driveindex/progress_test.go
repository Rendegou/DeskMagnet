package driveindex

import "testing"

func TestProgressKeepsSearchVersion(t *testing.T) {
	calls := 0
	m := &Manager{onChanged: func([]DriveStatus) { calls++ }}
	m.emitProgress()
	m.emitProgress()
	if calls != 2 || m.indexVersion.Load() != 0 {
		t.Fatal("progress invalidated searches")
	}
	m.emitStatuses()
	if calls != 3 || m.indexVersion.Load() != 1 {
		t.Fatal("index update failed to invalidate searches")
	}
}
