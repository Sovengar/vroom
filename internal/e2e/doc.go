// Package e2e holds the tests that need real infrastructure: the built binary and a
// live portless proxy. They carry the integration build tag, so the hermetic suite
// (make test, CI) never compiles them; the CD pipeline runs them through
// scripts/cd-infra.sh.
package e2e
