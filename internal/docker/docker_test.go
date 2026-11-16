package docker

import (
	"bufio"
	"slices"
	"strings"
	"testing"

	"github.com/docker/docker/api/types/container"
)

func TestSplitRepoTag(t *testing.T) {
	cases := []struct{ in, repo, tag string }{
		{"nginx:1.25", "nginx", "1.25"},
		{"nginx", "nginx", "latest"},
		{"localhost:5000/app:dev", "localhost:5000/app", "dev"},
		{"localhost:5000/app", "localhost:5000/app", "latest"},
	}
	for _, c := range cases {
		repo, tag := splitRepoTag(c.in)
		if repo != c.repo || tag != c.tag {
			t.Errorf("splitRepoTag(%q) = %q, %q; want %q, %q", c.in, repo, tag, c.repo, c.tag)
		}
	}
}

func TestShortID(t *testing.T) {
	if got := shortID("sha256:0123456789abcdef"); got != "0123456789ab" {
		t.Errorf("got %q", got)
	}
	if got := shortID("abc"); got != "abc" {
		t.Errorf("got %q", got)
	}
}

func TestMemUsageNoUnderflow(t *testing.T) {
	v := &container.StatsResponse{}
	v.MemoryStats.Usage = 100
	v.MemoryStats.Stats = map[string]uint64{"inactive_file": 500}
	if got := calculateMemUsageUnixNoCache(v); got != 100 {
		t.Errorf("got %v; want 100", got)
	}
	v.MemoryStats.Stats = map[string]uint64{"inactive_file": 40}
	if got := calculateMemUsageUnixNoCache(v); got != 60 {
		t.Errorf("got %v; want 60", got)
	}
}

func TestParseLogLine(t *testing.T) {
	l := parseLogLine("2024-01-02T03:04:05.123456789Z hello world")
	if l.Text != "hello world" || l.Timestamp == "--:--:--" {
		t.Errorf("got %+v", l)
	}
	if l := parseLogLine("no timestamp here"); l.Text != "no timestamp here" {
		t.Errorf("got %+v", l)
	}
}

func TestReadLineCutsLongLines(t *testing.T) {
	r := bufio.NewReaderSize(strings.NewReader(strings.Repeat("x", 100)+"\nnext\n\nlast"), 16)
	var got []string
	for {
		line, err := readLine(r)
		got = append(got, line)
		if err != nil {
			break
		}
	}
	if want := []string{strings.Repeat("x", 16), "next", "", "last"}; !slices.Equal(got, want) {
		t.Errorf("got %q; want %q", got, want)
	}
}

func TestStatusIsUp(t *testing.T) {
	for s, want := range map[ContainerStatus]bool{
		StatusRunning: true, StatusPaused: true, "restarting": true,
		StatusStopped: false, StatusCreated: false, "dead": false,
	} {
		if s.IsUp() != want {
			t.Errorf("%q.IsUp() = %v", s, !want)
		}
	}
}
