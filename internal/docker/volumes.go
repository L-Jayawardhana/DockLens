package docker

import (
	"context"
	"sort"
	"time"

	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/volume"
)

func (c *Client) Volumes(ctx context.Context) ([]Volume, error) {
	volumes, err := c.cli.VolumeList(ctx, volume.ListOptions{})
	if err != nil {
		return nil, err
	}

	// Volumes not referenced by any container.
	dangling := make(map[string]bool)
	if dl, err := c.cli.VolumeList(ctx, volume.ListOptions{Filters: filters.NewArgs(filters.Arg("dangling", "true"))}); err == nil {
		for _, v := range dl.Volumes {
			dangling[v.Name] = true
		}
	}

	var results []Volume
	for _, v := range volumes.Volumes {
		created, _ := time.Parse(time.RFC3339, v.CreatedAt)
		size := int64(-1)
		if v.UsageData != nil && v.UsageData.Size >= 0 {
			size = v.UsageData.Size
		}
		results = append(results, Volume{
			Name:       v.Name,
			Driver:     v.Driver,
			MountPoint: v.Mountpoint,
			Size:       size,
			Created:    created,
			Orphaned:   dangling[v.Name],
		})
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Name < results[j].Name })
	return results, nil
}
