// Package docker wraps the Docker Engine SDK and exposes the data DockLens
// displays as plain Go types. It has no UI code; formatting is up to callers.
package docker

import (
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
)

// ContainerStatus is the container state reported by Docker ("running", "exited", ...).
type ContainerStatus string

const (
	StatusRunning ContainerStatus = "running"
	StatusStopped ContainerStatus = "exited"
	StatusPaused  ContainerStatus = "paused"
	StatusCreated ContainerStatus = "created"
)

// IsUp reports whether the container counts as "up" for the start/stop toggle.
func (s ContainerStatus) IsUp() bool {
	return s == StatusRunning || s == StatusPaused || s == "restarting"
}

type Container struct {
	ID      string
	Name    string
	Image   string
	Status  ContainerStatus
	Ports   string
	Created time.Time
	CPU     float64 // percent
	Memory  float64 // MiB
	MemMax  float64 // MiB
	Network string

	// Docker Compose metadata, read from the container's labels. Project is
	// empty for containers not started by Compose.
	Project    string
	Service    string
	ProjectDir string

	// Raw stats from this refresh, used as the previous sample for CPU% next time.
	stats *container.StatsResponse
}

type LogLine struct {
	Timestamp string
	Text      string
}

type Image struct {
	ID      string
	Name    string
	Tag     string
	Size    int64
	Created time.Time
}

// Layer is one entry of an image's history.
type Layer struct {
	CreatedBy string
	Size      int64
}

type Volume struct {
	Name       string
	Driver     string
	MountPoint string
	Size       int64 // bytes; -1 when Docker doesn't report it
	Created    time.Time
	Orphaned   bool
}

type Network struct {
	ID         string
	Name       string
	Driver     string
	Scope      string
	Subnet     string
	Containers []string
}

// SystemInfo combines `docker info`, `docker version` and `docker system df`.
type SystemInfo struct {
	DockerVersion string
	APIVersion    string
	OS            string
	Arch          string
	Kernel        string
	TotalMemory   int64
	CPUs          int
	Containers    int
	ContainersUp  int
	Images        int
	StorageDriver string
	DiskTotal     string // as reported by the storage driver, or "N/A"

	DiskUsed       int64
	ImagesSize     int64
	VolumesSize    int64
	BuildCacheSize int64
	Reclaimable    int64
}

// DiskUsage is `docker system df`, in bytes.
type DiskUsage struct {
	Images      int64
	Volumes     int64
	BuildCache  int64
	Reclaimable int64

	VolumeSizes map[string]int64 // by volume name
}

func (d DiskUsage) Total() int64 { return d.Images + d.Volumes + d.BuildCache }

// PruneReport summarizes a system prune.
type PruneReport struct {
	Removed   int
	Reclaimed uint64
}

// shortID returns the 12-char short form of a Docker ID, with or without
// the "sha256:" prefix.
func shortID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
