package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/docker/docker/api/types/container"
)

// Labels Docker Compose puts on every container it creates. The Supabase CLI
// sets the Compose project label too, plus its own working-dir label.
const (
	labelProject         = "com.docker.compose.project"
	labelService         = "com.docker.compose.service"
	labelWorkingDir      = "com.docker.compose.project.working_dir"
	labelSupabaseWorkdir = "com.supabase.cli.workdir"
)

const statsTimeout = 5 * time.Second

func firstLabel(labels map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := labels[k]; v != "" {
			return v
		}
	}
	return ""
}

// Containers lists all containers, running and stopped, with live CPU and
// memory for running ones. Pass the previous result as prev so CPU% can be
// computed from two samples.
func (c *Client) Containers(ctx context.Context, prev []Container) ([]Container, error) {
	containers, err := c.cli.ContainerList(ctx, container.ListOptions{All: true})
	if err != nil {
		return nil, err
	}

	// Index previous stats for fast lookup
	prevMap := make(map[string]*container.StatsResponse)
	for _, p := range prev {
		prevMap[p.ID] = p.stats
	}

	results := make([]Container, 0, len(containers))
	for _, ct := range containers {
		name := "unknown"
		if len(ct.Names) > 0 {
			name = strings.TrimPrefix(ct.Names[0], "/")
		}

		// Docker lists IPv4 and IPv6 bindings separately; show each mapping once.
		var ports []string
		seen := map[string]bool{}
		for _, p := range ct.Ports {
			port := fmt.Sprintf("%d/%s", p.PrivatePort, p.Type)
			if p.PublicPort != 0 {
				port = fmt.Sprintf("%d:%d/%s", p.PublicPort, p.PrivatePort, p.Type)
			}
			if !seen[port] {
				seen[port] = true
				ports = append(ports, port)
			}
		}

		var networks []string
		if ct.NetworkSettings != nil {
			for netName := range ct.NetworkSettings.Networks {
				networks = append(networks, netName)
			}
			sort.Strings(networks)
		}
		network := strings.Join(networks, ", ")
		if network == "" {
			network = "none"
		}

		results = append(results, Container{
			ID:      shortID(ct.ID),
			Name:    name,
			Image:   ct.Image,
			Status:  ContainerStatus(ct.State),
			Ports:   strings.Join(ports, ", "),
			Created: time.Unix(ct.Created, 0),
			Network: network,

			Project:    ct.Labels[labelProject],
			Service:    ct.Labels[labelService],
			ProjectDir: firstLabel(ct.Labels, labelWorkingDir, labelSupabaseWorkdir),
		})
	}

	// Up containers first, then stopped ones; alphabetical within each group.
	sort.SliceStable(results, func(i, j int) bool {
		ui, uj := results[i].Status.IsUp(), results[j].Status.IsUp()
		if ui != uj {
			return ui
		}
		return results[i].Name < results[j].Name
	})

	// Fetch stats for running containers concurrently: each one-shot stats call
	// is a separate round-trip to the daemon, so doing them serially makes the
	// refresh scale linearly with the number of running containers. They get
	// their own deadline: one stuck container must not hold up the list.
	ctx, cancel := context.WithTimeout(ctx, statsTimeout)
	defer cancel()
	var wg sync.WaitGroup
	for i := range results {
		if results[i].Status != StatusRunning {
			continue
		}
		wg.Add(1)
		go func(res *Container) {
			defer wg.Done()
			stats, err := c.cli.ContainerStatsOneShot(ctx, res.ID)
			if err != nil {
				return
			}
			defer stats.Body.Close()
			var v container.StatsResponse
			if err := json.NewDecoder(stats.Body).Decode(&v); err != nil {
				return
			}
			res.stats = &v

			// CPU% needs two samples; use the previous tick's stats. On the
			// first tick there is none, so CPU reads 0 until the next refresh.
			prevStats := prevMap[res.ID]
			if prevStats == nil {
				prevStats = &v
			}
			res.CPU = calculateCPUPercent(&v, prevStats)
			res.Memory = calculateMemUsageUnixNoCache(&v) / 1024 / 1024
			res.MemMax = float64(v.MemoryStats.Limit) / 1024 / 1024
		}(&results[i])
	}
	wg.Wait()
	return results, nil
}

func calculateCPUPercent(current, previous *container.StatsResponse) float64 {
	if current == nil || previous == nil {
		return 0.0
	}

	var (
		cpuPercent     = 0.0
		systemDelta    = float64(current.CPUStats.SystemUsage) - float64(previous.CPUStats.SystemUsage)
		containerDelta = float64(current.CPUStats.CPUUsage.TotalUsage) - float64(previous.CPUStats.CPUUsage.TotalUsage)
		onlineCPUs     = float64(current.CPUStats.OnlineCPUs)
	)

	if onlineCPUs == 0.0 {
		onlineCPUs = float64(len(current.CPUStats.CPUUsage.PercpuUsage))
	}

	if systemDelta > 0.0 && containerDelta > 0.0 {
		cpuPercent = (containerDelta / systemDelta) * onlineCPUs * 100.0
	}
	return cpuPercent
}

// calculateMemUsageUnixNoCache mirrors the docker CLI: subtract page cache,
// which is reported as "total_inactive_file" (cgroup v1) or "inactive_file"
// (cgroup v2). Guards against underflow of the unsigned values.
func calculateMemUsageUnixNoCache(v *container.StatsResponse) float64 {
	usage := v.MemoryStats.Usage
	cache, ok := v.MemoryStats.Stats["total_inactive_file"]
	if !ok {
		cache = v.MemoryStats.Stats["inactive_file"]
	}
	if cache < usage {
		return float64(usage - cache)
	}
	return float64(usage)
}
