// Package proxy defines the engine-agnostic contract vroom uses to publish stable service routes.
// Adapters (portless today, caddy tomorrow) implement Engine; UI and orchestration code depend only on this package.
package proxy

import (
	"context"
	"errors"
	"regexp"
	"strings"
)

// Route result states published in JSON: registered means the URL was actually seen working.
const (
	StatusRegistered = "registered"
	StatusDegraded   = "degraded"
)

// Engine lifecycle states shown by the TUI icon.
const (
	EngineRunning     = "running"
	EngineStopped     = "stopped"
	EngineUnavailable = "unavailable"
)

// Degradation reasons are machine-readable because agents branch on them.
const (
	ReasonPortlessMissing   = "portless_not_found"
	ReasonPortlessFailed    = "portless_failed"
	ReasonPortlessTimeout   = "portless_timeout"
	ReasonProxyNotRunning   = "proxy_not_running"
	ReasonProxyUnreachable  = "proxy_unreachable"
	ReasonRouteConflict     = "route_conflict"
	ReasonPortUnresolved    = "port_unresolved"
	ReasonInvalidName       = "route_invalid_name"
	ReasonRouteNotServed    = "route_not_served"
	ReasonCancelled         = "cancelled"
	ReasonEngineUnsupported = "engine_unsupported"
	ReasonEngineStartFailed = "engine_start_failed"
)

// ErrProxyNotRunning is the engine-neutral no-proxy signal.
var ErrProxyNotRunning = errors.New("proxy: no proxy running (proxy.port absent)")

// Result is deliberately tri-state: Url is published only when it was seen working.
type Result struct {
	Name   string
	Host   string
	Status string
	Url    string
	Reason string
	Port   int
	// Written is not the same as verified: an unverified route is still ours and must keep its handle.
	Registered bool
	// HeldPort is the port a conflicting route points at, so a fallback warning can say who holds the stable name; 0 when no conflict was read.
	HeldPort int
}

func (r Result) Succeeded() bool { return r.Status == StatusRegistered }

// WithReason degrades the state without undoing the fact: a route written while the proxy was down is still ours.
func (r Result) WithReason(reason string) Result {
	r.Status = StatusDegraded
	r.Reason = reason
	r.Url = ""
	return r
}

func Degraded(name, reason string) Result {
	return Result{Name: name, Host: Hostname(name), Status: StatusDegraded, Reason: reason}
}

// Ownership is a revocable lease, not a port: a persisted port never expires, so anyone reusing the name with it would inherit the right to be stomped.
type Ownership struct {
	Owned bool
	// Port is the port recorded at registration, never the live one: it is the proof the name is still ours.
	Port int
}

// Authorises exists as a method because a port match alone is the bug: ownership is what authorises, and only while it is unrevoked.
func (o Ownership) Authorises(existing int) bool {
	return o.Owned && o.Port > 0 && o.Port == existing
}

const HostSuffix = ".localhost"

var sanitizer = regexp.MustCompile(`[^a-z0-9.-]+`)
var consecutiveDots = regexp.MustCompile(`\.{2,}`)

// Hostname normalizes a route name exactly like portless does, so a name already ending in HostSuffix is not doubled.
func Hostname(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.ReplaceAll(n, HostSuffix, "")
	n = sanitizer.ReplaceAllString(n, "-")
	n = consecutiveDots.ReplaceAllString(n, ".")
	n = strings.Trim(n, "-.")
	n = strings.TrimRight(n, "-")
	if n == "" {
		return ""
	}
	if strings.HasSuffix(n, HostSuffix) {
		return n
	}
	return n + HostSuffix
}

// EngineStatus describes the global routing engine so the UI can render one icon without knowing the adapter.
type EngineStatus struct {
	Engine    string
	State     string
	Available bool
	Running   bool
	Port      int
	Reason    string
}

// Engine is the swappable routing adapter contract. Lifecycle errors never block service startup:
// route failures degrade to warnings, exactly like an absent engine.
type Engine interface {
	Name() string
	Status(ctx context.Context) EngineStatus
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Lookup(name string) (port int, found bool, err error)
	ApplyContext(ctx context.Context, name string, port int, prev Ownership) Result
	RemoveAbsent(name string) error
}
