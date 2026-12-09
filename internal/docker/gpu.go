package docker

import (
	"context"

	"github.com/closer/devc/internal/config"
	"github.com/closer/devc/internal/ui"
)

// ResolveGPU decides whether to attach GPUs for req by checking the daemon's
// registered runtimes for nvidia, as devcontainers/cli does.
func ResolveGPU(ctx context.Context, req config.GPURequirement) bool {
	if req == config.GPUNone {
		return false
	}
	hasRuntime := false
	if cli, err := GetClient(); err == nil {
		if info, err := cli.Info(ctx); err == nil {
			_, hasRuntime = info.Runtimes["nvidia"]
		}
	}
	attach, warn := req.AttachGPU(hasRuntime)
	if warn {
		ui.PrintWarn("GPU required but nvidia runtime not found", "starting without GPU")
	}
	if attach {
		ui.PrintDone("GPU", "all")
	}
	return attach
}
