package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/closer/devc/internal/ui"
)

type Workspace struct {
	Dir  string
	Name string // directory basename (for display and workspace folder)
	ID   string // unique identifier: {basename}-{hash(abs_path)[:8]}
}

type DevcontainerConfig struct {
	Image                 string
	Build                 *BuildConfig
	Features              map[string]map[string]interface{}
	RemoteUser            string
	RemoteWorkspaceFolder string
	ContainerEnv          map[string]string
	OnCreateCommand       json.RawMessage
	PostCreateCommand     json.RawMessage
	PostStartCommand      json.RawMessage
	GPU                   GPURequirement
	Raw                   map[string]json.RawMessage
}

type BuildConfig struct {
	Dockerfile string            `json:"dockerfile"`
	Context    string            `json:"context"`
	Args       map[string]string `json:"args"`
	Target     string            `json:"target"`
}

func ParseDevcontainerConfig(ws Workspace) (*DevcontainerConfig, error) {
	raw, err := ReadDevcontainerJSON(ws)
	if err != nil {
		return nil, err
	}

	cfg := &DevcontainerConfig{
		RemoteWorkspaceFolder: "/workspaces/" + ws.Name,
		Raw:                   raw,
	}

	if v, ok := raw["image"]; ok {
		_ = json.Unmarshal(v, &cfg.Image)
	}
	if v, ok := raw["build"]; ok {
		var bc BuildConfig
		if err := json.Unmarshal(v, &bc); err == nil {
			cfg.Build = &bc
		}
	}
	if v, ok := raw["features"]; ok {
		_ = json.Unmarshal(v, &cfg.Features)
	}
	if v, ok := raw["remoteUser"]; ok {
		var u string
		if err := json.Unmarshal(v, &u); err == nil && u != "" {
			cfg.RemoteUser = u
		}
	}
	if v, ok := raw["workspaceFolder"]; ok {
		var f string
		if err := json.Unmarshal(v, &f); err == nil && f != "" {
			cfg.RemoteWorkspaceFolder = f
		}
	}
	if v, ok := raw["containerEnv"]; ok {
		_ = json.Unmarshal(v, &cfg.ContainerEnv)
	}
	if v, ok := raw["onCreateCommand"]; ok {
		cfg.OnCreateCommand = v
	}
	if v, ok := raw["postCreateCommand"]; ok {
		cfg.PostCreateCommand = v
	}
	if v, ok := raw["postStartCommand"]; ok {
		cfg.PostStartCommand = v
	}

	cfg.GPU = ParseGPURequirement(raw)

	return cfg, nil
}

func ResolveWorkspace(dir string) (Workspace, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return Workspace{}, fmt.Errorf("resolve workspace: %w", err)
	}
	name := filepath.Base(abs)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(abs)))[:8]
	return Workspace{Dir: abs, Name: name, ID: name + "-" + hash}, nil
}

func EnsureDevcontainerJSON(ws Workspace) error {
	dcDir := filepath.Join(ws.Dir, ".devcontainer")
	dcJSON := filepath.Join(dcDir, "devcontainer.json")
	if _, err := os.Stat(dcJSON); err == nil {
		return nil
	}
	if err := os.MkdirAll(dcDir, 0o755); err != nil {
		return err
	}
	content := fmt.Sprintf("{\n  \"name\": %q,\n  \"image\": \"mcr.microsoft.com/devcontainers/base:ubuntu\"\n}\n", ws.Name)
	ui.PrintDone("Generated devcontainer.json", dcJSON)
	return os.WriteFile(dcJSON, []byte(content), 0o644)
}

// ReadDevcontainerJSON reads devcontainer.json with host-side variables
// (${localEnv:...}, ${localWorkspaceFolder}, ...) already substituted.
func ReadDevcontainerJSON(ws Workspace) (map[string]json.RawMessage, error) {
	dcJSON := filepath.Join(ws.Dir, ".devcontainer", "devcontainer.json")
	data, err := os.ReadFile(dcJSON)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse devcontainer.json: %w", err)
	}

	sub := substitution{lookupEnv: os.LookupEnv, localWorkspaceFolder: ws.Dir}
	sub.containerWorkspaceFolder = "/workspaces/" + ws.Name
	if wf, ok := doc["workspaceFolder"].(string); ok && wf != "" {
		if sub.containerWorkspaceFolder, err = sub.str(wf); err != nil {
			return nil, err
		}
	}

	raw := make(map[string]json.RawMessage, len(doc))
	for k, v := range doc {
		if v, err = sub.value(v); err != nil {
			return nil, err
		}
		if raw[k], err = json.Marshal(v); err != nil {
			return nil, err
		}
	}
	return raw, nil
}

func ComposeFiles(ws Workspace, raw map[string]json.RawMessage) []string {
	dcf, ok := raw["dockerComposeFile"]
	if !ok {
		return nil
	}
	dcDir := filepath.Join(ws.Dir, ".devcontainer")

	// Try as string first
	var single string
	if err := json.Unmarshal(dcf, &single); err == nil {
		return []string{filepath.Join(dcDir, single)}
	}
	// Try as array
	var arr []string
	if err := json.Unmarshal(dcf, &arr); err == nil {
		result := make([]string, len(arr))
		for i, f := range arr {
			result[i] = filepath.Join(dcDir, f)
		}
		return result
	}
	return nil
}

func CollectPorts(raw map[string]json.RawMessage, cliPorts []string) []string {
	ports := append([]string{}, cliPorts...)
	seen := make(map[string]bool)
	for _, p := range ports {
		seen[p] = true
	}

	addPort := func(s string) {
		if !seen[s] {
			seen[s] = true
			ports = append(ports, s)
		}
	}

	// forwardPorts: array of numbers
	if fp, ok := raw["forwardPorts"]; ok {
		var nums []json.Number
		if err := json.Unmarshal(fp, &nums); err == nil {
			for _, n := range nums {
				if i, err := n.Int64(); err == nil {
					addPort(fmt.Sprintf("%d", i))
				}
			}
		}
	}

	// appPort: int, string, or array
	if ap, ok := raw["appPort"]; ok {
		// Try number
		var num json.Number
		if err := json.Unmarshal(ap, &num); err == nil {
			if i, err := num.Int64(); err == nil {
				addPort(fmt.Sprintf("%d", i))
			}
		} else {
			// Try string
			var s string
			if err := json.Unmarshal(ap, &s); err == nil {
				addPort(s)
			} else {
				// Try array
				var arr []json.RawMessage
				if err := json.Unmarshal(ap, &arr); err == nil {
					for _, elem := range arr {
						var n json.Number
						if err := json.Unmarshal(elem, &n); err == nil {
							if i, err := n.Int64(); err == nil {
								addPort(fmt.Sprintf("%d", i))
							}
						} else {
							var str string
							if err := json.Unmarshal(elem, &str); err == nil {
								addPort(str)
							}
						}
					}
				}
			}
		}
	}

	return ports
}

// ResolvePort converts a port string to host:container format.
// If the port is already in host:container format, it's returned as-is.
// If it's a bare number (e.g. "3000"), it tries host=3000 first, then increments
// the host port until an available one is found.
func ResolvePort(port string) string {
	if strings.Contains(port, ":") {
		return port
	}
	containerPort, err := strconv.Atoi(port)
	if err != nil {
		return port
	}
	hostPort := containerPort
	for i := 0; i < 100; i++ {
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", hostPort))
		if err == nil {
			_ = ln.Close()
			if hostPort != containerPort {
				ui.PrintWarn("Port remapped", fmt.Sprintf("%d → %d", containerPort, hostPort))
			}
			return fmt.Sprintf("%d:%d", hostPort, containerPort)
		}
		hostPort++
	}
	// Give up, let Docker decide
	ui.PrintWarn("No host port available", fmt.Sprintf("%d", containerPort))
	return port
}

// ResolveAllPorts resolves bare port numbers to host:container format.
func ResolveAllPorts(ports []string) []string {
	resolved := make([]string, len(ports))
	for i, p := range ports {
		resolved[i] = ResolvePort(p)
	}
	return resolved
}

// GPURequirement is hostRequirements.gpu from devcontainer.json.
type GPURequirement int

const (
	GPUNone GPURequirement = iota
	GPUOptional
	GPURequired
)

// ParseGPURequirement accepts true/false, "optional", "required", or an
// object ({"cores": n, "memory": "..."}), which requests a GPU.
func ParseGPURequirement(raw map[string]json.RawMessage) GPURequirement {
	var hr struct {
		GPU json.RawMessage `json:"gpu"`
	}
	if err := json.Unmarshal(raw["hostRequirements"], &hr); err != nil || len(hr.GPU) == 0 {
		return GPUNone
	}
	var v any
	if err := json.Unmarshal(hr.GPU, &v); err != nil {
		return GPUNone
	}
	switch v := v.(type) {
	case bool:
		if v {
			return GPURequired
		}
	case string:
		switch v {
		case "optional":
			return GPUOptional
		case "required":
			return GPURequired
		}
	case map[string]any:
		return GPURequired
	}
	return GPUNone
}

// AttachGPU reports whether to attach GPUs given whether the Docker daemon
// has the nvidia runtime, and whether to warn that a required GPU is missing.
// It mirrors devcontainers/cli: a missing runtime never fails the start.
func (r GPURequirement) AttachGPU(hasNvidiaRuntime bool) (attach, warn bool) {
	if r == GPUNone {
		return false, false
	}
	return hasNvidiaRuntime, !hasNvidiaRuntime && r == GPURequired
}
