package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	d "media_harness/crawler_proxy/biz/domain/job"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

type Process struct {
	Python, Source, Script, Data, SignHost, SignPort string
	Isolated                                         bool
	owned                                            sync.Map
}

func (p *Process) Ready() bool {
	for _, v := range []string{p.Python, p.Script, filepath.Join(p.Source, "main.py"), filepath.Join(filepath.Dir(p.Script), "export_results.py")} {
		if info, err := os.Stat(v); err != nil || !info.Mode().IsRegular() || v == p.Python && info.Mode().Perm()&0111 == 0 {
			return false
		}
	}
	return true
}
func (p *Process) Run(ctx context.Context, j d.Job, cookie []byte) ([]d.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !filepath.IsLocal(j.ID) || filepath.Base(j.ID) != j.ID || j.ID == "." {
		return nil, errors.New("invalid task id")
	}
	dir := filepath.Join(p.Data, j.ID)
	var lock *os.File
	if p.Isolated {
		var err error
		lock, err = p.workerLock()
		if err != nil {
			return nil, err
		}
		defer lock.Close()
	} else if err := os.MkdirAll(p.Data, 0700); err != nil {
		return nil, err
	}
	// Refuse reuse, including symlinks or stale output from a previous run.
	if err := os.Mkdir(dir, 0700); err != nil {
		return nil, err
	}
	if p.Isolated {
		p.owned.Store(j.ID, struct{}{})
	}
	body, err := json.Marshal(map[string]any{"platform": j.Platform, "operation": j.Operation, "keywords": j.Params.Keywords, "urls": j.Params.URLs, "max_items": j.Params.MaxItems, "comments": j.Params.Comments, "cookie": string(cookie)})
	if err != nil {
		return nil, err
	}
	defer clear(body)
	cmd := exec.CommandContext(ctx, p.Python, p.Script, p.Source, dir)
	cmd.Dir = dir
	if lock != nil {
		cmd.ExtraFiles = []*os.File{lock}
	}
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "PYTHONUNBUFFERED=1", "SIGN_SRV_HOST=" + p.SignHost, "SIGN_SRV_PORT=" + p.SignPort}
	cmd.Stdin = bytes.NewReader(body)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	runErr := cmd.Run()
	if ctx.Err() != nil && cmd.Process != nil {
		// WaitDelay kills the leader only. Stop any surviving descendants
		// before attempting to read the task database.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if info, err := os.Lstat(filepath.Join(dir, "results.sqlite")); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, errors.New("missing worker database")
	}
	exportCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	export := exec.CommandContext(exportCtx, p.Python, filepath.Join(filepath.Dir(p.Script), "export_results.py"), j.Platform, dir)
	export.Env = cmd.Env
	if lock != nil {
		export.ExtraFiles = []*os.File{lock}
	}
	export.Stdout = io.Discard
	export.Stderr = io.Discard
	if err := export.Run(); err != nil {
		return nil, err
	}
	file, err := os.Open(filepath.Join(dir, "results.json"))
	if err != nil {
		if runErr != nil {
			return nil, runErr
		}
		return nil, err
	}
	defer file.Close()
	const limit = 64 << 20
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("invalid result file")
	}
	var wire []struct {
		Kind    string          `json:"kind"`
		Payload json.RawMessage `json:"payload"`
	}
	decoder := json.NewDecoder(io.LimitReader(file, limit+1))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&wire) != nil || wire == nil || decoder.Decode(new(any)) != io.EOF {
		return nil, errors.New("invalid worker output")
	}
	items := make([]d.Result, 0, len(wire))
	for _, v := range wire {
		if v.Kind == "" || len(v.Kind) > 128 || len(v.Payload) == 0 || v.Payload[0] != '{' {
			return nil, errors.New("invalid worker result")
		}
		items = append(items, d.Result{Kind: v.Kind, Payload: string(v.Payload)})
	}
	return items, runErr
}
