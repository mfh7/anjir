package ledger

import "testing"

// TestNewTaskRecordsDecision: a task made after SetNewTaskDecision carries the
// decision id; before it, and after clearing it, the task carries none.
func TestNewTaskRecordsDecision(t *testing.T) {
	l, err := Open(t.TempDir() + "/ledger.db")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	plain, _ := l.NewTask("plain", "one-shot", "")
	l.SetNewTaskDecision(7)
	backed, _ := l.NewTask("backed", "one-shot", "")
	l.SetNewTaskDecision(0)
	after, _ := l.NewTask("after", "one-shot", "")
	for id, want := range map[string]int64{plain: 0, backed: 7, after: 0} {
		task, err := l.Task(id)
		if err != nil || task.Decision != want {
			t.Errorf("%s decision = %d, %v; want %d", id, task.Decision, err, want)
		}
	}
	tasks, err := l.Tasks()
	if err != nil || len(tasks) != 3 || tasks[1].Decision != 7 {
		t.Errorf("Tasks = %+v, %v", tasks, err)
	}
}

// TestOldLedgerHasNoTaskDecision: a v4 ledger opens (the column is added), and
// its old task shows no decision; read-only on the unmigrated file works too.
func TestOldLedgerHasNoTaskDecision(t *testing.T) {
	path := writeV4Ledger(t)
	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly on v4: %v", err)
	}
	task, err := ro.Task("T-1")
	ro.Close()
	if err != nil || task.Decision != 0 || task.Title != "Old task" {
		t.Fatalf("read-only v4 task = %+v, %v", task, err)
	}
	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open v4: %v", err)
	}
	defer l.Close()
	if task, err := l.Task("T-1"); err != nil || task.Decision != 0 {
		t.Fatalf("migrated old task = %+v, %v", task, err)
	}
	l.SetNewTaskDecision(3)
	id, err := l.NewTask("new", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if task, _ := l.Task(id); task.Decision != 3 {
		t.Errorf("new task on migrated ledger decision = %d, want 3", task.Decision)
	}
}
