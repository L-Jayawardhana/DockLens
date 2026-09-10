package docker

import (
	"context"
	"strings"
	"time"

	"github.com/docker/docker/api/types/image"
)

func (c *Client) Images(ctx context.Context) ([]Image, error) {
	images, err := c.cli.ImageList(ctx, image.ListOptions{})
	if err != nil {
		return nil, err
	}

	var results []Image
	for _, img := range images {
		name, tag := "<none>", "<none>"
		if len(img.RepoTags) > 0 {
			name, tag = splitRepoTag(img.RepoTags[0])
		}

		results = append(results, Image{
			ID:      shortID(img.ID),
			Name:    name,
			Tag:     tag,
			Size:    img.Size,
			Created: time.Unix(img.Created, 0),
		})
	}
	return results, nil
}

// splitRepoTag splits "repo:tag" on the last colon after the last slash, so
// registry ports ("localhost:5000/app:1.0") are kept in the repo name.
func splitRepoTag(ref string) (string, string) {
	i := strings.LastIndex(ref, ":")
	if i < 0 || strings.Contains(ref[i+1:], "/") {
		return ref, "latest"
	}
	return ref[:i], ref[i+1:]
}

// ImageHistory returns the image's layers, base layer first (Dockerfile order).
func (c *Client) ImageHistory(ctx context.Context, imageID string) ([]Layer, error) {
	history, err := c.cli.ImageHistory(ctx, imageID)
	if err != nil {
		return nil, err
	}
	// The API returns newest layer first.
	layers := []Layer{}
	for i := len(history) - 1; i >= 0; i-- {
		h := history[i]
		cmd := strings.TrimSpace(strings.TrimPrefix(h.CreatedBy, "/bin/sh -c #(nop) "))
		if cmd == "" {
			cmd = "<missing>"
		}
		layers = append(layers, Layer{CreatedBy: cmd, Size: h.Size})
	}
	return layers, nil
}
