package docker

import (
	"context"
	"fmt"

	"github.com/docker/docker/api/types/build"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
)

// Client is a connection to the Docker daemon.
type Client struct {
	cli *client.Client
}

// New connects using the standard Docker environment (DOCKER_HOST etc.).
func New() (*Client, error) {
	cli, err := client.NewClientWithOpts(client.FromEnv, client.WithAPIVersionNegotiation())
	if err != nil {
		return nil, err
	}
	return &Client{cli: cli}, nil
}

func (c *Client) Close() error       { return c.cli.Close() }
func (c *Client) DaemonHost() string { return c.cli.DaemonHost() }

func (c *Client) StartContainer(ctx context.Context, id string) error {
	return c.cli.ContainerStart(ctx, id, container.StartOptions{})
}

func (c *Client) StopContainer(ctx context.Context, id string) error {
	return c.cli.ContainerStop(ctx, id, container.StopOptions{})
}

func (c *Client) RestartContainer(ctx context.Context, id string) error {
	return c.cli.ContainerRestart(ctx, id, container.StopOptions{})
}

func (c *Client) KillContainer(ctx context.Context, id string) error {
	return c.cli.ContainerKill(ctx, id, "KILL")
}

func (c *Client) RemoveContainer(ctx context.Context, id string) error {
	return c.cli.ContainerRemove(ctx, id, container.RemoveOptions{})
}

func (c *Client) RemoveImage(ctx context.Context, ref string) error {
	_, err := c.cli.ImageRemove(ctx, ref, image.RemoveOptions{PruneChildren: true})
	return err
}

func (c *Client) RemoveVolume(ctx context.Context, name string) error {
	return c.cli.VolumeRemove(ctx, name, false)
}

func (c *Client) RemoveNetwork(ctx context.Context, id string) error {
	return c.cli.NetworkRemove(ctx, id)
}

// Prune removes unused containers, images, volumes, networks and build cache.
func (c *Client) Prune(ctx context.Context) (PruneReport, error) {
	var r PruneReport
	args := filters.NewArgs()

	containers, err := c.cli.ContainersPrune(ctx, args)
	if err != nil {
		return r, fmt.Errorf("containers prune failed: %w", err)
	}
	r.Removed += len(containers.ContainersDeleted)
	r.Reclaimed += containers.SpaceReclaimed

	images, err := c.cli.ImagesPrune(ctx, args)
	if err != nil {
		return r, fmt.Errorf("images prune failed: %w", err)
	}
	r.Removed += len(images.ImagesDeleted)
	r.Reclaimed += images.SpaceReclaimed

	volumes, err := c.cli.VolumesPrune(ctx, args)
	if err != nil {
		return r, fmt.Errorf("volumes prune failed: %w", err)
	}
	r.Removed += len(volumes.VolumesDeleted)
	r.Reclaimed += volumes.SpaceReclaimed

	networks, err := c.cli.NetworksPrune(ctx, args)
	if err != nil {
		return r, fmt.Errorf("networks prune failed: %w", err)
	}
	r.Removed += len(networks.NetworksDeleted)

	if cache, err := c.cli.BuildCachePrune(ctx, build.CachePruneOptions{All: true}); err == nil && cache != nil {
		r.Removed += len(cache.CachesDeleted)
		r.Reclaimed += cache.SpaceReclaimed
	}
	return r, nil
}
