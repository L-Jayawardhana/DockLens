package docker

import (
	"context"
	"sort"
	"strings"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
)

func (c *Client) Networks(ctx context.Context) ([]Network, error) {
	networks, err := c.cli.NetworkList(ctx, network.ListOptions{})
	if err != nil {
		return nil, err
	}

	// The list endpoint doesn't include attached containers, so work them out
	// from the running containers.
	running, err := c.cli.ContainerList(ctx, container.ListOptions{})
	if err != nil {
		return nil, err
	}
	attached := map[string][]string{} // network ID → container names
	for _, ct := range running {
		if ct.NetworkSettings == nil || len(ct.Names) == 0 {
			continue
		}
		for _, ep := range ct.NetworkSettings.Networks {
			if ep != nil {
				attached[ep.NetworkID] = append(attached[ep.NetworkID], strings.TrimPrefix(ct.Names[0], "/"))
			}
		}
	}

	var results []Network
	for _, n := range networks {
		subnet := "N/A"
		if len(n.IPAM.Config) > 0 {
			subnet = n.IPAM.Config[0].Subnet
		}

		containers := attached[n.ID]
		sort.Strings(containers)

		results = append(results, Network{
			ID:         shortID(n.ID),
			Name:       n.Name,
			Driver:     n.Driver,
			Scope:      n.Scope,
			Subnet:     subnet,
			Containers: containers,
		})
	}
	return results, nil
}
