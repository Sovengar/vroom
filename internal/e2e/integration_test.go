//go:build integration

package e2e_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"vroom/internal/portless"
)

// WHAT THIS PROVES THAT THE HERMETIC SUITE CANNOT
//
// The suite replaces portless with a double, so it can only show that vroom asks the
// right thing of an interface. Here the proxy is a real node process, the route is a
// real entry in an isolated routes.json, and the binary under test is the artifact the
// release publishes: a URL that answers with the app's own body is the only evidence
// that a dynamic port, the PORT hand-off, the alias and the proxy agree.
//
// It runs in the CD pipeline only (scripts/cd-infra.sh). Nothing here touches the
// operator's ~/.portless: PORTLESS_STATE_DIR is a temp dir and the proxy is ours.

const marker = "vroom-e2e-ok"

func TestStartPublishesARealRouteAndStopRevokesIt(t *testing.T) {
	requireE2E(t)
	bin := binary(t)
	stateDir, proxyPort := isolatedProxy(t)

	root := t.TempDir()
	home := filepath.Join(root, "home")
	proj := filepath.Join(root, "e2e")
	for _, dir := range []string{home, proj} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(proj, "serve.py"), []byte(serveScript), 0o644); err != nil {
		t.Fatal(err)
	}
	// by_workspace_hostname is the interesting layer: an ephemeral port the app learns
	// only through PORT, published under a stable hostname. A non-git directory has no
	// branch to prefix the name with, so the hostname is the manifest name.
	manifest := "name = \"e2e\"\n" +
		"port = 4321\n" +
		"url_generation = \"by_workspace_hostname\"\n" +
		"commands.start.run = \"python3 serve.py\"\n"
	if err := os.WriteFile(filepath.Join(proj, ".vroom.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}

	env := isolatedEnv(home, stateDir)

	// -- start -------------------------------------------------------------
	out := run(t, bin, proj, env, "start", "e2e")
	var started struct {
		OK  bool `json:"ok"`
		Pid int  `json:"pid"`
	}
	if err := json.Unmarshal([]byte(out), &started); err != nil {
		t.Fatalf("start did not answer JSON: %v\n%s", err, out)
	}
	if !started.OK || started.Pid <= 0 {
		t.Fatalf("start did not report a running service: %s", out)
	}
	// A stop even when an assertion below fails: a leaked app holds a port and its route.
	t.Cleanup(func() { _, _ = runAllowFail(bin, proj, env, "stop", "e2e") })

	// -- the route is published and it really answers ----------------------
	info := project(t, bin, proj, env, "e2e")
	if info.Status != "running" {
		t.Errorf("status = %q after start, want running", info.Status)
	}
	if info.Route == nil || info.Route.Name == "" {
		t.Fatalf("start published no route, so there is nothing to probe: %+v", info.Route)
	}
	// registered or degraded records VROOM's own probe window; what this test proves is
	// whether the address serves, so that is what it asserts. When the proxy picks the
	// route up through its 3s polling fallback instead of the fs.watch debounce (the
	// container case, measured), the first probe lands inside the window and the Meta
	// keeps degraded even though the route is in routes.json and answers a second later.
	if info.Route.Status != "registered" && info.Route.Status != "degraded" {
		t.Errorf("route status = %q, want registered or degraded", info.Route.Status)
	}
	host := portless.Hostname(info.Route.Name)
	if info.Route.URL != "" {
		host = hostOf(t, info.Route.URL)
	}
	if body := waitBody(t, host, proxyPort, marker, 20*time.Second); body != marker {
		// The three files that decide routing: the aliases the CLI wrote, the port the
		// proxy reads and the proxy's own log. Without them a red here says "404" and
		// nothing about which of the four parties disagreed.
		diagnose(t, stateDir)
		t.Fatalf("the published address served %q, want the app's own body %q", body, marker)
	}
	if info.Port == 4321 {
		t.Error("the port must be the ephemeral one the proxy routes to, not the declared 4321")
	}

	// Serving and having VERIFIED are two facts. The route reaches the proxy either
	// through the 100ms fs.watch debounce or through its 3s polling fallback, so this
	// re-read polls for the verdict instead of tolerating degraded: a route that keeps
	// reporting degraded while it serves means vroom's own probe never learned the
	// answer, which is the regression this test exists to catch.
	waitRegistered(t, bin, proj, env, "e2e", 15*time.Second)

	// -- stop revokes the route -------------------------------------------
	out = run(t, bin, proj, env, "stop", "e2e")
	var stopped struct {
		OK bool `json:"ok"`
	}
	if err := json.Unmarshal([]byte(out), &stopped); err != nil || !stopped.OK {
		t.Fatalf("stop did not report ok: %v\n%s", err, out)
	}

	if body := get(t, host, proxyPort); body == marker {
		t.Error("the app still answers after stop, so the process outlived it")
	}
	// The pid start reported, checked directly: a stop that revokes the route and
	// leaves the process running would pass every assertion above.
	waitGone(t, started.Pid, 5*time.Second)
	// The proxy must no longer route the alias: a 200 here would mean a stop that ends
	// the process but leaves the name published.
	deadline := time.Now().Add(5 * time.Second)
	for {
		status, err := probe(host, proxyPort)
		if err == nil && status == http.StatusNotFound {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the route survived stop: status=%d err=%v", status, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// A minimal app written the way the docs tell a real one to be written: bind the PORT
// the environment gives, never the manifest's number.
const serveScript = `import os, http.server
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        body = b"vroom-e2e-ok"
        self.send_response(200)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
    def log_message(self, *a):
        pass
http.server.HTTPServer(("127.0.0.1", int(os.environ.get("PORT", "4321"))), H).serve_forever()
`

type projectInfo struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Port   int    `json:"port"`
	Route  *struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		URL    string `json:"url"`
	} `json:"route"`
}

func project(t *testing.T, bin, dir string, env []string, name string) projectInfo {
	t.Helper()
	out := run(t, bin, dir, env, "list")
	var list struct {
		Projects []projectInfo `json:"projects"`
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		t.Fatalf("list did not answer JSON: %v\n%s", err, out)
	}
	for _, p := range list.Projects {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("%q is not in the scan: %s", name, out)
	return projectInfo{}
}

// A throwaway HOME and XDG tree: no config, state or log of the operator can reach the
// binary, and nothing it writes can reach them either.
func isolatedEnv(home, stateDir string) []string {
	return append(os.Environ(),
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"XDG_DATA_HOME="+filepath.Join(home, ".local/share"),
		"XDG_STATE_HOME="+filepath.Join(home, ".local/state"),
		"PORTLESS_STATE_DIR="+stateDir,
		"PORTLESS_HTTPS=0",
		"PORTLESS_SYNC_HOSTS=0",
	)
}

func binary(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("VROOM_BIN"); bin != "" {
		// Absolute, because every invocation below runs the binary with a fixture
		// directory as cwd: a relative VROOM_BIN resolves to nothing there.
		abs, err := filepath.Abs(bin)
		if err != nil {
			strictFail(t, "VROOM_BIN=%q cannot be resolved: %v", bin, err)
			return ""
		}
		return abs
	}
	// go test runs with the package directory as cwd.
	if abs, err := filepath.Abs("../../bin/vroom"); err == nil {
		if _, err := os.Stat(abs); err == nil {
			return abs
		}
	}
	strictFail(t, "no built binary: run make build (or set VROOM_BIN)")
	return ""
}

// isolatedProxy starts OUR proxy on a free port with its own state dir, so the
// operator's proxy (if any) is neither used nor pruned.
func isolatedProxy(t *testing.T) (string, int) {
	t.Helper()
	bin := portlessBin(t)
	stateDir := t.TempDir()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	// The SAME protocol switches the binary gets below, and written out rather than
	// inherited: a proxy started with TLS on listens on an HTTPS port, so a plain HTTP
	// probe never reaches it and the route looks unserved while it is perfectly served.
	cmd := exec.Command(bin, "proxy", "start", "-p", strconv.Itoa(port))
	cmd.Env = append(os.Environ(),
		"PORTLESS_STATE_DIR="+stateDir,
		"PORTLESS_HTTPS=0",
		"PORTLESS_SYNC_HOSTS=0",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		strictFail(t, "could not start an isolated proxy: %v: %s", err, out)
	}
	// Registered before the wait: a proxy that started and never opened the port still
	// has to be reaped.
	t.Cleanup(func() { stopProxy(stateDir) })
	waitPort(t, port)
	return stateDir, port
}

func portlessBin(t *testing.T) string {
	t.Helper()
	if bin := os.Getenv("PORTLESS_BIN"); bin != "" {
		return bin
	}
	if bin, err := exec.LookPath("portless"); err == nil {
		return bin
	}
	strictFail(t, "no portless installed: npm install -g portless@0.15.6")
	return ""
}

// stopProxy kills by PID instead of running portless proxy stop: the state dir is ours,
// but a stop command would also drop whatever else that proxy knew about.
func stopProxy(stateDir string) {
	raw, err := os.ReadFile(filepath.Join(stateDir, "proxy.pid"))
	if err != nil {
		return
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		return
	}
	_ = syscall.Kill(pid, syscall.SIGTERM)
}

func waitPort(t *testing.T, port int) {
	t.Helper()
	for range 60 {
		c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	strictFail(t, "the isolated proxy never opened port %d", port)
}

func hostOf(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		t.Fatalf("the published url is not a url: %q", raw)
	}
	return u.Hostname()
}

// waitRegistered polls the CLI's own verdict, because the propagation window is
// asynchronous and the only honest assertion is on the settled state.
func waitRegistered(t *testing.T, bin, dir string, env []string, name string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		info := project(t, bin, dir, env, name)
		if info.Route != nil && info.Route.Status == "registered" {
			return
		}
		if time.Now().After(deadline) {
			last := "<no route>"
			if info.Route != nil {
				last = info.Route.Status
			}
			t.Fatalf("the route served but its status stayed %s, so vroom never verified it", last)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// waitGone polls the pid: ESRCH is the proof the process is gone, and any other error
// (EPERM included) is not evidence of death.
func waitGone(t *testing.T, pid int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("pid %d is still alive after stop: %v", pid, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// diagnose prints what decides routing when the probe fails: the aliases on disk, the
// port the proxy advertises and the tail of its log.
func diagnose(t *testing.T, stateDir string) {
	t.Helper()
	for _, name := range []string{"routes.json", "proxy.port"} {
		if data, err := os.ReadFile(filepath.Join(stateDir, name)); err == nil {
			t.Logf("%s: %s", name, data)
		} else {
			t.Logf("%s: %v", name, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(stateDir, "proxy.log")); err == nil {
		tail := string(data)
		if len(tail) > 2000 {
			tail = tail[len(tail)-2000:]
		}
		t.Logf("proxy.log tail:\n%s", tail)
	} else {
		t.Logf("proxy.log: %v", err)
	}
}

// waitBody polls the proxy: the route reaches its cache asynchronously (100ms debounce
// or the 3s polling fallback), and the app behind takes its own time to bind, so the
// first request is expected to be a 404 or a 502 and the assertion is on the settled
// answer, not on the race.
func waitBody(t *testing.T, host string, proxyPort int, want string, timeout time.Duration) string {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var last string
	for {
		if body := get(t, host, proxyPort); body == want {
			return body
		} else {
			last = body
		}
		if time.Now().After(deadline) {
			return last
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// get returns the body served for host through the proxy, or "" when nothing came back.
func get(t *testing.T, host string, proxyPort int) string {
	t.Helper()
	status, body, err := do(host, proxyPort)
	if err != nil || status != http.StatusOK {
		return ""
	}
	return body
}

func probe(host string, proxyPort int) (int, error) {
	status, _, err := do(host, proxyPort)
	return status, err
}

// Through the proxy on purpose: the hostname only exists in its routing table, so
// resolving it directly would test the DNS of the machine instead of the route.
func do(host string, proxyPort int) (int, string, error) {
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/", proxyPort), nil)
	if err != nil {
		return 0, "", err
	}
	req.Host = host
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	buf := make([]byte, 256)
	n, _ := resp.Body.Read(buf)
	return resp.StatusCode, string(buf[:n]), nil
}

func run(t *testing.T, bin, dir string, env []string, args ...string) string {
	t.Helper()
	out, err := runAllowFail(bin, dir, env, args...)
	if err != nil {
		t.Fatalf("vroom %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func runAllowFail(bin, dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// Opt-in twice over: the build tag keeps these out of the suite, and the variable keeps
// a tagged run from starting proxies by surprise. STRICT is for the pipeline: a green
// CD run that silently skipped every real-infra test would prove nothing.
func requireE2E(t *testing.T) {
	t.Helper()
	if os.Getenv("VROOM_E2E") != "1" {
		t.Skip("real infrastructure: set VROOM_E2E=1 (needs portless and bin/vroom)")
	}
}

// strictFail is a failure, always: inside VROOM_E2E=1 there is no "skipped for lack of
// infrastructure", because that is the report that reads green while proving nothing.
// The single opt-in is requireE2E below.
func strictFail(t *testing.T, format string, args ...any) {
	t.Helper()
	t.Fatalf(format, args...)
}
