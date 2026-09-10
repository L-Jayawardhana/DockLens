package docker

import (
	"context"

	"github.com/docker/docker/api/types/network"
)

func (c *Client) Networks(ctx context.Context) ([]Network, error) {
	networks, err := c.cli.NetworkList(ctx, network.ListOptions{})
	if err != nil {
		return nil, err
	}

	var results []Network
	for _, n := range networks {
		subnet := "N/A"
		if len(n.IPAM.Config) > 0 {
			subnet = n.IPAM.Config[0].Subnet
		}

		var containers []string
		for _, ep := range n.Containers {
			containers = append(containers, ep.Name)
		}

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
