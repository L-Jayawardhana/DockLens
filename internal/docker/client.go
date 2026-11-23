package docker

import (
	"context"
	"fmt"
	"net/http"

	"github.com/docker/docker/api/types/build"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/client"
	"github.com/docker/go-connections/tlsconfig"
)

// Client is a connection to the Docker daemon.
type Client struct {
	cli *client.Client
	ep  endpoint
}

// New connects to the daemon the docker CLI would use: $DOCKER_HOST, the
// active Docker context, or the default socket (see host.go).
func New() (*Client, error) {
	ep, err := resolveEndpoint()
	if err != nil {
		return nil, err
	}
	var opts []client.Opt
	if ep.useTLS {
		tlsCfg, err := tlsconfig.Client(tlsconfig.Options{
			CAFile: ep.ca, CertFile: ep.cert, KeyFile: ep.key,
			InsecureSkipVerify: ep.skipVerify,
			ExclusiveRootPools: ep.ca != "",
		})
		if err != nil {
			return nil, fmt.Errorf("TLS settings for %s: %w", ep.host, err)
		}
		opts = append(opts, client.WithHTTPClient(&http.Client{
			Transport:     &http.Transport{TLSClientConfig: tlsCfg},
			CheckRedirect: client.CheckRedirect,
		}))
	}
	opts = append(opts, client.WithHost(ep.host), client.WithVersionFromEnv(), client.WithAPIVersionNegotiation())
	cli, err := client.NewClientWithOpts(opts...)
	if err != nil {
		return nil, err
	}
	return &Client{cli: cli, ep: ep}, nil
}

func (c *Client) Close() error       { return c.cli.Close() }
func (c *Client) DaemonHost() string { return c.cli.DaemonHost() }

// CLI returns the docker CLI settings that reach the same daemon.
func (c *Client) CLI() CLIConfig { return c.ep.cli() }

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

// Prune does what `docker system prune --volumes` does, and also clears the
// whole build cache: it removes stopped containers, dangling (untagged)
// images, anonymous volumes not in use, and unused networks. Tagged images and
// named volumes are kept.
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
