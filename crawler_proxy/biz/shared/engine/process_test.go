package engine

import (
	"context"
	d "media_harness/crawler_proxy/biz/domain/job"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestProcessCancellationRetainsCommittedResults(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 required")
	}
	root := t.TempDir()
	script := filepath.Join(root, "worker.py")
	code := `import json,sqlite3,sys,time,os
from pathlib import Path
request=json.load(sys.stdin)
assert request['cookie']=='private-fixture'
assert 'private-fixture' not in str(os.environ)
p=Path(sys.argv[2])
with sqlite3.connect(p/'results.sqlite') as c:
 c.execute('CREATE TABLE douyin_aweme (title TEXT)')
 c.execute("INSERT INTO douyin_aweme VALUES ('fixture')")
 c.commit()
(p/'ready').touch()
time.sleep(60)
`
	if err := os.WriteFile(script, []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	export, err := os.ReadFile("../../../script/export_results.py")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "export_results.py"), export, 0600); err != nil {
		t.Fatal(err)
	}
	process := &Process{Python: python, Source: root, Script: script, Data: root}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type outcome struct {
		items []d.Result
		err   error
	}
	result := make(chan outcome, 1)
	go func() {
		items, err := process.Run(ctx, d.Job{ID: "fixture-job", Platform: "dy"}, []byte("private-fixture"))
		result <- outcome{items, err}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(root, "fixture-job", "ready")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("worker did not commit")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case out := <-result:
		if out.err == nil || len(out.items) != 1 || out.items[0].Kind != "douyin_aweme" {
			t.Fatalf("cancel lost committed result: %v %v", out.items, out.err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not terminate worker")
	}
}

func TestRecoveryAndOutputIsolation(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 required")
	}
	root := t.TempDir()
	p := &Process{Python: python, Data: root, Source: root, Script: filepath.Join(root, "worker.py"), Isolated: true}
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("main.py", "")
	write("worker.py", `from pathlib import Path
Path("results.sqlite").write_bytes(b"fixture")`)
	write("export_results.py", `from pathlib import Path
import sys
(Path(sys.argv[2])/"results.json").write_text("[] trailing")`)
	if !p.Ready() {
		t.Fatal("expected local fixture ready")
	}
	lock, err := p.workerLock()
	if err != nil {
		t.Fatal(err)
	}
	if p.CheckRecovery(t.Context()) == nil {
		t.Fatal("restarted over an active process")
	}
	lock.Close()
	if err := p.CheckRecovery(t.Context()); err != nil {
		t.Fatal(err)
	}
	const id = "00000000-0000-4000-8000-000000000001"
	run := func(id string) error {
		_, err := p.Run(t.Context(), d.Job{ID: id, Platform: "dy"}, []byte("test"))
		return err
	}
	if err := run(id); err == nil || err.Error() != "invalid worker output" {
		t.Fatalf("invalid export accepted: %v", err)
	}
	if err := run(id); !os.IsExist(err) {
		t.Fatal("reused a previous task folder")
	}
	if err := run("../escape"); err == nil {
		t.Fatal("accepted directory traversal")
	}
	if p.Cleanup("../escape") == nil {
		t.Fatal("unsafe cleanup")
	}
	other := &Process{Data: root, Isolated: true}
	if other.Cleanup(id) != nil {
		t.Fatal("cleanup should skip unknown jobs")
	}
	if _, err := os.Stat(filepath.Join(root, id)); err != nil {
		t.Fatal("removed output owned by another process")
	}
	if err := p.Cleanup(id); err != nil {
		t.Fatal(err)
	}
	write("worker.py", "pass")
	if err := run(id); err == nil || err.Error() != "missing worker database" {
		t.Fatalf("missing database accepted: %v", err)
	}
}
