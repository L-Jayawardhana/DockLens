package ui

import (
	"context"

	"github.com/L-Jayawardhana/DockLens/internal/docker"
)

// Docker is everything the UI needs from the daemon. *docker.Client
// implements it; tests can use a fake.
type Docker interface {
	DaemonHost() string
	CLI() docker.CLIConfig

	Containers(ctx context.Context, prev []docker.Container) ([]docker.Container, error)
	Images(ctx context.Context) ([]docker.Image, error)
	Volumes(ctx context.Context) ([]docker.Volume, error)
	Networks(ctx context.Context) ([]docker.Network, error)
	SystemInfo(ctx context.Context) (docker.SystemInfo, error)
	DiskUsage(ctx context.Context) (docker.DiskUsage, error)
	ImageHistory(ctx context.Context, imageID string) ([]docker.Layer, error)
	FollowLogs(ctx context.Context, id, tail string, emit func([]docker.LogLine) bool) error

	StartContainer(ctx context.Context, id string) error
	StopContainer(ctx context.Context, id string) error
	RestartContainer(ctx context.Context, id string) error
	KillContainer(ctx context.Context, id string) error
	RemoveContainer(ctx context.Context, id string) error
	RemoveImage(ctx context.Context, ref string) error
	RemoveVolume(ctx context.Context, name string) error
	RemoveNetwork(ctx context.Context, id string) error
	Prune(ctx context.Context) (docker.PruneReport, error)
}

var _ Docker = (*docker.Client)(nil)
