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
