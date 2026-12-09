package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSubstitutionStr(t *testing.T) {
	env := map[string]string{"DISPLAY": ":1", "EMPTY": ""}
	s := substitution{
		lookupEnv:                func(k string) (string, bool) { v, ok := env[k]; return v, ok },
		localWorkspaceFolder:     "/home/u/proj",
		containerWorkspaceFolder: "/workspaces/app",
	}
	cases := map[string]string{
		"${localEnv:DISPLAY}":                    ":1",
		"${env:DISPLAY}":                         ":1",
		"${localEnv:MISSING}":                    "",
		"${localEnv:MISSING:fallback}":           "fallback",
		"${localEnv:EMPTY:fallback}":             "",
		"a=${localEnv:DISPLAY} b=${env:MISSING}": "a=:1 b=",
		"${localWorkspaceFolder}/x":              "/home/u/proj/x",
		"${localWorkspaceFolderBasename}":        "proj",
		"${containerWorkspaceFolder}":            "/workspaces/app",
		"${containerWorkspaceFolderBasename}":    "app",
		"${containerEnv:PATH}":                   "${containerEnv:PATH}",
		"${devcontainerId}":                      "${devcontainerId}",
		"$HOME and ${":                           "$HOME and ${",
	}
	for in, want := range cases {
		got, err := s.str(in)
		if err != nil || got != want {
			t.Errorf("str(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := s.str("${localEnv}"); err == nil {
		t.Error("str(${localEnv}) should fail without a variable name")
	}
}

func TestReadDevcontainerJSON_Substitutes(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".devcontainer"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEVC_TEST_DISPLAY", ":0")
	content := `{
		"workspaceFolder": "/src/${localWorkspaceFolderBasename}",
		"containerEnv": {"DISPLAY": "${localEnv:DEVC_TEST_DISPLAY}", "WS": "${containerWorkspaceFolder}"},
		"mounts": ["source=${localWorkspaceFolder}/cache,target=/cache,type=bind"],
		"forwardPorts": [3000],
		"hostRequirements": {"cpus": 4, "gpu": "optional"}
	}`
	if err := os.WriteFile(filepath.Join(dir, ".devcontainer", "devcontainer.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	ws := Workspace{Dir: dir, Name: filepath.Base(dir), ID: "x"}

	cfg, err := ParseDevcontainerConfig(ws)
	if err != nil {
		t.Fatal(err)
	}
	wantWS := "/src/" + filepath.Base(dir)
	if cfg.RemoteWorkspaceFolder != wantWS {
		t.Errorf("RemoteWorkspaceFolder = %q, want %q", cfg.RemoteWorkspaceFolder, wantWS)
	}
	if cfg.ContainerEnv["DISPLAY"] != ":0" || cfg.ContainerEnv["WS"] != wantWS {
		t.Errorf("ContainerEnv = %v", cfg.ContainerEnv)
	}
	var mounts []string
	if err := json.Unmarshal(cfg.Raw["mounts"], &mounts); err != nil || len(mounts) != 1 || !strings.HasPrefix(mounts[0], "source="+dir+"/cache,") {
		t.Errorf("mounts = %v, %v", mounts, err)
	}
	if string(cfg.Raw["forwardPorts"]) != "[3000]" {
		t.Errorf("forwardPorts = %s", cfg.Raw["forwardPorts"])
	}
	if cfg.GPU != GPUOptional {
		t.Errorf("GPU = %v", cfg.GPU)
	}
}
