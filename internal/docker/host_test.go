package docker

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cleanEnv points the docker CLI's configuration at an empty directory.
func cleanEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_TLS", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH"} {
		t.Setenv(k, "")
	}
	t.Setenv("DOCKER_CONFIG", dir)
	return dir
}

func writeContext(t *testing.T, dir, name, host string) {
	t.Helper()
	sum := sha256.Sum256([]byte(name))
	meta := filepath.Join(dir, "contexts", "meta", hex.EncodeToString(sum[:]))
	if err := os.MkdirAll(meta, 0o755); err != nil {
		t.Fatal(err)
	}
	data := `{"Name":"` + name + `","Endpoints":{"docker":{"Host":"` + host + `","SkipTLSVerify":false}}}`
	if err := os.WriteFile(filepath.Join(meta, "meta.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNewUsesActiveContext(t *testing.T) {
	dir := cleanEnv(t)
	writeContext(t, dir, "colima", "unix:///Users/me/.colima/default/docker.sock")
	writeContext(t, dir, "other", "unix:///other.sock")
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"currentContext":"colima"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	check := func(host, args string) {
		t.Helper()
		c, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if c.DaemonHost() != host || strings.Join(c.CLI().Args, " ") != args {
			t.Errorf("got %s %v; want %s %s", c.DaemonHost(), c.CLI().Args, host, args)
		}
	}
	check("unix:///Users/me/.colima/default/docker.sock", "--context colima")
	t.Setenv("DOCKER_CONTEXT", "other")
	check("unix:///other.sock", "--context other")
	t.Setenv("DOCKER_HOST", "tcp://10.0.0.1:2375")
	check("tcp://10.0.0.1:2375", "--host tcp://10.0.0.1:2375")
}

func TestDockerHostVariants(t *testing.T) {
	dir := cleanEnv(t)
	if err := os.WriteFile(filepath.Join(dir, "ca.pem"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DOCKER_HOST", "127.0.0.1:2375")
	ep, err := resolveEndpoint()
	if err != nil || ep.host != "tcp://127.0.0.1:2375" || ep.useTLS {
		t.Errorf("no scheme: %+v, %v", ep, err)
	}
	t.Setenv("DOCKER_TLS", "1")
	if ep, _ = resolveEndpoint(); !ep.useTLS || !ep.skipVerify {
		t.Errorf("DOCKER_TLS: %+v", ep)
	}
	t.Setenv("DOCKER_TLS_VERIFY", "1")
	if ep, _ = resolveEndpoint(); !ep.useTLS || ep.skipVerify || ep.ca != filepath.Join(dir, "ca.pem") || ep.cert != "" {
		t.Errorf("DOCKER_TLS_VERIFY: %+v", ep)
	}
	t.Setenv("DOCKER_HOST", "ssh://me@host")
	if _, err := New(); err == nil || !strings.Contains(err.Error(), "ssh") {
		t.Errorf("ssh host: err = %v", err)
	}
}

func TestBrokenConfigIsIgnored(t *testing.T) {
	dir := cleanEnv(t)
	for _, data := range []string{"", "{bad"} {
		if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := New(); err != nil {
			t.Errorf("config %q: %v", data, err)
		}
	}
}

func TestUnusableContextIsAnError(t *testing.T) {
	dir := cleanEnv(t)
	t.Setenv("DOCKER_CONTEXT", "gone")
	if _, err := New(); err == nil || !strings.Contains(err.Error(), `"gone" not found`) {
		t.Errorf("missing context: err = %v", err)
	}
	writeContext(t, dir, "remote", "ssh://me@host")
	t.Setenv("DOCKER_CONTEXT", "remote")
	if _, err := New(); err == nil || !strings.Contains(err.Error(), "ssh") {
		t.Errorf("ssh context: err = %v", err)
	}
}

func TestPickSocket(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "live.sock")
	l, err := net.Listen("unix", live)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	missing := filepath.Join(dir, "missing.sock")

	if got := pickSocket("unix://"+missing, []string{missing, live}); got != "unix://"+live {
		t.Errorf("default missing: got %s", got)
	}
	if got := pickSocket("unix://"+missing, []string{missing}); got != "unix://"+missing {
		t.Errorf("nothing listening: got %s", got)
	}
	if got := pickSocket("unix://"+live, nil); got != "unix://"+live {
		t.Errorf("default works: got %s", got)
	}
}
