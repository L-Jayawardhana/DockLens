package docker

import (
	"context"

	"github.com/docker/docker/api/types"
)

// SystemInfo returns daemon details and disk usage.
func (c *Client) SystemInfo(ctx context.Context) (SystemInfo, error) {
	info, err := c.cli.Info(ctx)
	if err != nil {
		return SystemInfo{}, err
	}

	version, _ := c.cli.ServerVersion(ctx)
	diskUsage, _ := c.cli.DiskUsage(ctx, types.DiskUsageOptions{})

	imagesSize := int64(0)
	volumesSize := int64(0)
	buildCacheSize := int64(0)
	reclaimableSize := int64(0)

	for _, img := range diskUsage.Images {
		if img == nil {
			continue
		}
		imagesSize += img.Size
		if img.Containers == 0 {
			reclaimableSize += max(img.Size, 0)
		}
	}

	for _, vol := range diskUsage.Volumes {
		if vol == nil || vol.UsageData == nil {
			continue
		}
		if vol.UsageData.Size > 0 {
			volumesSize += vol.UsageData.Size
		}
		if vol.UsageData.RefCount == 0 && vol.UsageData.Size > 0 {
			reclaimableSize += vol.UsageData.Size
		}
	}

	for _, cache := range diskUsage.BuildCache {
		if cache == nil {
			continue
		}
		if cache.Size > 0 {
			buildCacheSize += cache.Size
		}
		if !cache.InUse && cache.Size > 0 {
			reclaimableSize += cache.Size
		}
	}

	totalUsed := imagesSize + volumesSize + buildCacheSize
	diskTotal := "N/A"
	for _, kv := range info.DriverStatus {
		if len(kv) != 2 {
			continue
		}
		if kv[0] == "Data Space Total" || kv[0] == "Total Space" {
			diskTotal = kv[1]
			break
		}
	}

	return SystemInfo{
		DockerVersion:  version.Version,
		APIVersion:     version.APIVersion,
		OS:             info.OperatingSystem,
		Arch:           info.Architecture,
		Kernel:         info.KernelVersion,
		TotalMemory:    info.MemTotal,
		CPUs:           info.NCPU,
		Containers:     info.Containers,
		ContainersUp:   info.ContainersRunning,
		Images:         info.Images,
		StorageDriver:  info.Driver,
		DiskTotal:      diskTotal,
		DiskUsed:       totalUsed,
		ImagesSize:     imagesSize,
		VolumesSize:    volumesSize,
		BuildCacheSize: buildCacheSize,
		Reclaimable:    reclaimableSize,
	}, nil
}
