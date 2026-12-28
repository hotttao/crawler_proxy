package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the actual CLI in a multi-module workspace. A path normalization
// regression must not silently accept domain -> client/repository imports.
func TestArchitectureCLIInWorkspace(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "archcheck")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %s %v", out, err)
	}
	for _, tc := range []struct {
		name, layer string
		rejected    bool
	}{
		{"domain-to-client", "biz/client/remote", true},
		{"domain-to-repository", "biz/dal/repo/results", true},
		{"domain-to-shared", "biz/shared/value", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			files := map[string]string{
				"go.work":                           "go 1.26.3\nuse ./worker\n",
				"worker/go.mod":                     "module arch.example/worker\ngo 1.26.3\n",
				"worker/biz/domain/task/task.go":    "package task\nimport _ \"arch.example/worker/" + tc.layer + "\"\n",
				"worker/" + tc.layer + "/target.go": "package target\n",
			}
			for name, data := range files {
				path := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(data), 0644); err != nil {
					t.Fatal(err)
				}
			}
			git := exec.Command("git", "init", "-q", root)
			if out, err := git.CombinedOutput(); err != nil {
				t.Fatalf("git: %s %v", out, err)
			}
			cmd := exec.Command(binary)
			cmd.Dir = filepath.Join(root, "worker")
			cmd.Env = append(os.Environ(), "GOWORK="+filepath.Join(root, "go.work"))
			out, err := cmd.CombinedOutput()
			if tc.rejected {
				if err == nil || !strings.Contains(string(out), "domain-must-not-import-outer-layers") {
					t.Fatalf("expected dependency rejection: %s %v", out, err)
				}
			} else if err != nil || !strings.Contains(string(out), "architecture check passed") {
				t.Fatalf("allowed dependency rejected: %s %v", out, err)
			}
		})
	}
}

// Shared modules in the parent workspace are not in
// the service's go list ./... output, but must still obey layer boundaries.
func TestStandaloneServiceRejectsSharedDTOAndSiblingDomain(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "archcheck")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("%s %v", out, err)
	}
	for _, tc := range []struct{ target, rule string }{
		{"media_harness/internal/hertz_gen/model/example", "domain-must-not-import-outer-layers"},
		{"media_harness/worker/biz/domain/credential", "no-cross-domain-feature"},
	} {
		t.Run(tc.rule, func(t *testing.T) {
			root := t.TempDir()
			files := map[string]string{
				"worker/go.mod":                               "module media_harness/worker\ngo 1.26.3\nrequire media_harness/internal/hertz_gen v0.0.0\nreplace media_harness/internal/hertz_gen => ../internal/hertz_gen\n",
				"internal/hertz_gen/go.mod":                   "module media_harness/internal/hertz_gen\ngo 1.26.3\n",
				"internal/hertz_gen/model/example/example.go": "package example\n",
				"worker/biz/domain/task/task.go":              "package task\nimport _ \"" + tc.target + "\"\n",
				"worker/biz/domain/credential/credential.go":  "package credential\n",
			}
			for name, data := range files {
				path := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(data), 0644); err != nil {
					t.Fatal(err)
				}
			}
			if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
				t.Fatalf("%s %v", out, err)
			}
			cmd := exec.Command(binary)
			cmd.Dir = filepath.Join(root, "worker")
			cmd.Env = append(os.Environ(), "GOWORK=off")
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), tc.rule) {
				t.Fatalf("expected %s: %s %v", tc.rule, out, err)
			}
		})
	}
}

func TestHandlerCannotImportDAL(t *testing.T) {
	from := GoPackage{ImportPath: "media_harness/crawler_proxy/biz/handler/jobs"}
	violations := checkLayerRules(from, "biz/handler/jobs", "media_harness/crawler_proxy/biz/dal/repo", "biz/dal/repo", true)
	if len(violations) == 0 {
		t.Fatal("handler -> concrete repo accepted")
	}
	for _, target := range []string{"gorm.io/gorm", "database/sql"} {
		if len(checkLayerRules(from, "biz/handler/jobs", target, "", false)) == 0 {
			t.Fatalf("handler -> %s accepted", target)
		}
	}
	if got := checkLayerRules(from, "biz/handler/jobs", "media_harness/crawler_proxy/biz/service/jobs", "biz/service/jobs", true); len(got) != 0 {
		t.Fatal("handler -> service rejected")
	}
}
