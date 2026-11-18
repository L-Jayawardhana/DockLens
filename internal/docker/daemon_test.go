package docker

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/build"
	"github.com/docker/docker/api/types/image"
	"github.com/docker/docker/api/types/volume"
)

// fakeDaemon serves handler on a unix socket and returns a client for it.
func fakeDaemon(t *testing.T, handler func(path string, w http.ResponseWriter, r *http.Request)) *Client {
	t.Helper()
	cleanEnv(t)
	sock := filepath.Join(t.TempDir(), "d.sock")
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/_ping") {
			w.Header().Set("Api-Version", "1.51")
			return
		}
		handler(r.URL.Path, w, r)
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	t.Setenv("DOCKER_HOST", "unix://"+sock)
	c, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNetworksListAttachedContainers(t *testing.T) {
	c := fakeDaemon(t, func(path string, w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(path, "/networks") {
			fmt.Fprint(w, `[{"Id":"net1","Name":"shop"},{"Id":"net2","Name":"idle"}]`)
			return
		}
		fmt.Fprint(w, `[{"Id":"b","Names":["/web"],"NetworkSettings":{"Networks":{"shop":{"NetworkID":"net1"}}}},
			{"Id":"a","Names":["/db"],"NetworkSettings":{"Networks":{"shop":{"NetworkID":"net1"}}}}]`)
	})
	nets, err := c.Networks(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(nets[0].Containers, []string{"db", "web"}) || len(nets[1].Containers) != 0 {
		t.Errorf("got %+v", nets)
	}
}

func TestFollowLogsLeavesNothingRunning(t *testing.T) {
	frame := []byte("2024-01-02T03:04:05Z " + strings.Repeat("x", 500) + "\n")
	header := make([]byte, 8)
	header[0] = 1
	binary.BigEndian.PutUint32(header[4:], uint32(len(frame)))
	frame = append(header, frame...)

	c := fakeDaemon(t, func(path string, w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(path, "/logs") {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"Id":"x","Config":{"Tty":false}}`)
			return
		}
		for r.Context().Err() == nil { // a container that never stops logging
			if _, err := w.Write(frame); err != nil {
				return
			}
		}
	})
	for i := 0; i < 10; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		c.FollowLogs(ctx, "x", "200", func([]LogLine) bool { return true })
		cancel()
	}
	stuck := 0
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		buf := make([]byte, 1<<20)
		stuck = strings.Count(string(buf[:runtime.Stack(buf, true)]), "io.(*pipe).write(")
		if stuck == 0 {
			return
		}
	}
	t.Errorf("%d goroutines still blocked writing logs", stuck)
}

func TestSummarizeDiskUsage(t *testing.T) {
	got := summarizeDiskUsage(types.DiskUsage{
		LayersSize: 1000, // two 700-byte images sharing 400
		Images: []*image.Summary{
			{Size: 700, SharedSize: 400, Containers: 1},
			{Size: 700, SharedSize: 400},
		},
		Volumes: []*volume.Volume{
			{Name: "used", UsageData: &volume.UsageData{Size: 50, RefCount: 1}},
			{Name: "idle", UsageData: &volume.UsageData{Size: 30}},
			{Name: "unknown", UsageData: &volume.UsageData{Size: -1}},
		},
		BuildCache: []*build.CacheRecord{{Size: 10}, {Size: 20, InUse: true}, {Size: 40, Shared: true}},
	})
	if got.Images != 1000 || got.Volumes != 80 || got.BuildCache != 30 || got.Total() != 1110 {
		t.Errorf("sizes: %+v", got)
	}
	if want := int64(700 + 30 + 10); got.Reclaimable != want {
		t.Errorf("reclaimable = %d; want %d", got.Reclaimable, want)
	}
	if _, ok := got.VolumeSizes["unknown"]; ok || got.VolumeSizes["idle"] != 30 {
		t.Errorf("volume sizes: %v", got.VolumeSizes)
	}
}
