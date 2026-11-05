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
	"syscall"
	"time"
)

type Process struct{ Python, Source, Script, Data, SignHost, SignPort string }

func (p *Process) Ready() bool {
	for _, v := range []string{p.Python, p.Script, filepath.Join(p.Source, "main.py")} {
		if _, err := os.Stat(v); err != nil {
			return false
		}
	}
	return true
}
func (p *Process) Run(ctx context.Context, j d.Job, cookie []byte) ([]d.Result, error) {
	dir := filepath.Join(p.Data, j.ID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]any{"platform": j.Platform, "operation": j.Operation, "keywords": j.Params.Keywords, "urls": j.Params.URLs, "max_items": j.Params.MaxItems, "comments": j.Params.Comments, "cookie": string(cookie)})
	if err != nil {
		return nil, err
	}
	defer clear(body)
	cmd := exec.CommandContext(ctx, p.Python, p.Script, p.Source, dir)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "PYTHONUNBUFFERED=1", "SIGN_SRV_HOST=" + p.SignHost, "SIGN_SRV_PORT=" + p.SignPort}
	cmd.Stdin = bytes.NewReader(body)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	runErr := cmd.Run()
	exportCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	export := exec.CommandContext(exportCtx, p.Python, filepath.Join(filepath.Dir(p.Script), "export_results.py"), j.Platform, dir)
	export.Env = cmd.Env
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
	var wire []struct {
		Kind    string          `json:"kind"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.NewDecoder(io.LimitReader(file, 64<<20)).Decode(&wire); err != nil {
		return nil, err
	}
	items := make([]d.Result, 0, len(wire))
	for _, v := range wire {
		if !json.Valid(v.Payload) {
			return nil, errors.New("invalid worker result")
		}
		items = append(items, d.Result{Kind: v.Kind, Payload: string(v.Payload)})
	}
	return items, runErr
}
