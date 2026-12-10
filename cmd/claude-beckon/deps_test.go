package main

import (
	"os/exec"
	"strings"
	"testing"
)

// No network access at runtime (REQ-E-2, REQ-F-4, REQ-PR-7). Two rules:
//
//   - No package anywhere in the binary's graph may be a network client.
//   - None of this module's own packages may import anything network-capable.
//
// `net` and `net/url` do appear transitively: cobra's help templates pull in
// text/template, which imports net/url, and pflag offers IP-address flag
// types. Neither does I/O, so the graph-wide rule bans only clients.
var (
	netClients     = []string{"net/http", "net/http/httputil", "net/rpc", "net/smtp", "crypto/tls"}
	networkCapable = append([]string{"net", "net/url", "net/netip"}, netClients...)
)

const ourPrefix = "github.com/SteveVitali/claude-beckon/"

// networkViolations lists every rule broken by the graph of pkg.
func networkViolations(t *testing.T, pkg string) []string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}
	out, err := exec.Command("go", "list", "-deps", "-f", "{{.ImportPath}}\t{{join .Imports \" \"}}", pkg).Output()
	if err != nil {
		t.Fatalf("go list %s: %v", pkg, err)
	}
	var bad []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		p, imports, _ := strings.Cut(line, "\t")
		for _, c := range netClients {
			if p == c {
				bad = append(bad, p+" is linked into the binary")
			}
		}
		if !strings.HasPrefix(p, ourPrefix) {
			continue
		}
		for _, imp := range strings.Fields(imports) {
			for _, n := range networkCapable {
				if imp == n {
					bad = append(bad, p+" imports "+imp)
				}
			}
		}
	}
	return bad
}

func TestNoNetworkAccess(t *testing.T) {
	for _, v := range networkViolations(t, ".") {
		t.Errorf("%s; the shipped binary makes no network calls", v)
	}
}

// internal/shim is a test harness (REQ-TS-3): it must never be linked into
// the binary.
func TestShimIsTestOnly(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not available")
	}
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range strings.Fields(string(out)) {
		if p == ourPrefix+"internal/shim" || p == "testing" {
			t.Errorf("%s is linked into the binary", p)
		}
	}
}

// The negative case: a package of ours that imports net/http must be caught
// by both rules, or TestNoNetworkAccess proves nothing.
func TestNoNetworkAccessCatchesAClient(t *testing.T) {
	got := strings.Join(networkViolations(t, "./testdata/netclient"), "\n")
	for _, want := range []string{"net/http is linked into the binary", "netclient imports net/http"} {
		if !strings.Contains(got, want) {
			t.Errorf("violations %q do not include %q", got, want)
		}
	}
}
