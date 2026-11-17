package docker

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/docker/docker/client"
)

// The Docker SDK only knows DOCKER_HOST and /var/run/docker.sock; contexts are
// a docker CLI feature. On macOS the socket usually lives elsewhere (Docker
// Desktop, Colima, OrbStack, Rancher Desktop…) and is only reachable through
// the active context, so DockLens resolves the daemon the way the CLI does:
//
//  1. $DOCKER_HOST
//  2. the context named by $DOCKER_CONTEXT, else currentContext in config.json
//  3. the default socket, or, if nothing listens there, a well-known one

// CLIConfig tells the docker CLI how to reach the same daemon as the Client.
type CLIConfig struct {
	Args []string // global flags, placed before the subcommand
	Env  []string // KEY=VALUE settings a fresh terminal window wouldn't inherit
}

// endpoint is a resolved daemon address.
type endpoint struct {
	host          string
	context       string // Docker context it came from, if any
	useTLS        bool
	ca, cert, key string // TLS files, "" when absent
	skipVerify    bool
}

func resolveEndpoint() (endpoint, error) {
	dir := configDir()
	if host := os.Getenv(client.EnvOverrideHost); host != "" {
		return envEndpoint(host, dir)
	}
	name, err := activeContext(dir)
	if err != nil {
		return endpoint{}, err
	}
	if name != "" && name != "default" {
		return loadContext(dir, name)
	}
	if runtime.GOOS == "windows" {
		return endpoint{host: client.DefaultDockerHost}, nil
	}
	return endpoint{host: pickSocket(client.DefaultDockerHost, wellKnownSockets())}, nil
}

// errSSH explains why ssh:// hosts fail: the CLI runs its own ssh helper for
// them, which the SDK doesn't have.
var errSSH = errors.New("ssh:// hosts are not supported; forward the socket with `ssh -L` and point DOCKER_HOST at it")

// envEndpoint reads $DOCKER_HOST and the TLS variables that go with it, with
// the CLI's defaults rather than the SDK's.
func envEndpoint(host, dir string) (endpoint, error) {
	if !strings.Contains(host, "://") {
		host = "tcp://" + host
	}
	if strings.HasPrefix(host, "ssh://") {
		return endpoint{}, fmt.Errorf("DOCKER_HOST: %w", errSSH)
	}
	ep := endpoint{host: host}
	verify := os.Getenv(client.EnvTLSVerify) != ""
	if verify || os.Getenv("DOCKER_TLS") != "" {
		if certs := os.Getenv(client.EnvOverrideCertPath); certs != "" {
			dir = certs
		}
		ep.useTLS = true
		ep.skipVerify = !verify
		ep.findCerts(dir)
	}
	return ep, nil
}

// findCerts picks up the TLS files present in dir.
func (e *endpoint) findCerts(dir string) {
	for name, field := range map[string]*string{"ca.pem": &e.ca, "cert.pem": &e.cert, "key.pem": &e.key} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			*field = path
		}
	}
}

func configDir() string {
	if dir := os.Getenv("DOCKER_CONFIG"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".docker")
}

func activeContext(dir string) (string, error) {
	if name := os.Getenv("DOCKER_CONTEXT"); name != "" {
		return name, nil
	}
	path := filepath.Join(dir, "config.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var cfg struct {
		CurrentContext string `json:"currentContext"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return "", nil // empty or broken file: the CLI carries on without it too
	}
	return cfg.CurrentContext, nil
}

// loadContext reads a context from the CLI's store, where each context's
// directory is named after the SHA-256 of its name.
func loadContext(dir, name string) (endpoint, error) {
	sum := sha256.Sum256([]byte(name))
	id := hex.EncodeToString(sum[:])
	data, err := os.ReadFile(filepath.Join(dir, "contexts", "meta", id, "meta.json"))
	if err != nil {
		// Don't fall back to another daemon: the user would be looking at, and
		// removing things from, a different one than `docker` uses.
		return endpoint{}, fmt.Errorf("docker context %q not found (see `docker context ls`)", name)
	}
	var meta struct {
		Endpoints map[string]struct {
			Host          string
			SkipTLSVerify bool
		}
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return endpoint{}, fmt.Errorf("docker context %q: %w", name, err)
	}
	ep := endpoint{
		host:       meta.Endpoints["docker"].Host,
		context:    name,
		skipVerify: meta.Endpoints["docker"].SkipTLSVerify,
	}
	if ep.host == "" {
		return endpoint{}, fmt.Errorf("docker context %q has no docker endpoint", name)
	}
	if strings.HasPrefix(ep.host, "ssh://") {
		return endpoint{}, fmt.Errorf("docker context %q: %w", name, errSSH)
	}
	ep.findCerts(filepath.Join(dir, "contexts", "tls", id, "docker"))
	ep.useTLS = ep.ca != "" || ep.cert != "" || ep.skipVerify
	return ep, nil
}

// wellKnownSockets lists where Docker runtimes put their socket when they
// don't create /var/run/docker.sock.
func wellKnownSockets() []string {
	var paths []string
	if home, err := os.UserHomeDir(); err == nil {
		for _, p := range []string{
			".docker/run/docker.sock",     // Docker Desktop
			".orbstack/run/docker.sock",   // OrbStack
			".colima/default/docker.sock", // Colima
			".rd/docker.sock",             // Rancher Desktop
		} {
			paths = append(paths, filepath.Join(home, p))
		}
	}
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		paths = append(paths, filepath.Join(dir, "docker.sock")) // rootless
	}
	return paths
}

// pickSocket returns def unless nothing is listening there and one of the
// alternatives accepts connections. Other errors, such as missing permission,
// keep def so that the user sees them.
func pickSocket(def string, alternatives []string) string {
	err := dialUnix(strings.TrimPrefix(def, "unix://"))
	if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ECONNREFUSED) {
		return def
	}
	for _, path := range alternatives {
		if dialUnix(path) == nil {
			return "unix://" + path
		}
	}
	return def
}

func dialUnix(path string) error {
	conn, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return err
	}
	return conn.Close()
}

// cli returns the docker CLI settings matching the endpoint.
func (e endpoint) cli() CLIConfig {
	cfg := CLIConfig{Args: []string{"--host", e.host}}
	if e.context != "" {
		cfg.Args = []string{"--context", e.context}
	}
	for _, k := range []string{"DOCKER_CONFIG", "DOCKER_TLS_VERIFY", "DOCKER_TLS", "DOCKER_CERT_PATH", "DOCKER_API_VERSION"} {
		if v := os.Getenv(k); v != "" {
			cfg.Env = append(cfg.Env, k+"="+v)
		}
	}
	return cfg
}
