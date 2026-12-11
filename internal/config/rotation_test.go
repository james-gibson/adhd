package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeRotationConfig writes a config with a rotation block and loads it.
func writeRotationConfig(t *testing.T, body string) (*Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "adhd.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return Load(path)
}

// TestRotationIsOnByDefault is acceptance criterion 1: a deployment rotates
// unless it says otherwise, and the interval is one public tick.
func TestRotationIsOnByDefault(t *testing.T) {
	cfg, err := writeRotationConfig(t, "mcp_server:\n  enabled: true\n  addr: \":0\"\n")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	policy := cfg.RotationPolicy()
	if !policy.Enabled {
		t.Fatal("rotation is off by default; it is the intended default (#74)")
	}
	if policy.Interval != DefaultRotationInterval {
		t.Fatalf("interval = %s, want %s", policy.Interval, DefaultRotationInterval)
	}
	if !strings.Contains(policy.Summary(), "enabled") {
		t.Fatalf("summary = %q, want an enabled statement", policy.Summary())
	}
}

// TestRotationConfigCanTurnItOff keeps the file authoritative for a deployment
// that wants a still surface, and names the reason in status.
func TestRotationConfigCanTurnItOff(t *testing.T) {
	cfg, err := writeRotationConfig(t, `mcp_server:
  enabled: true
  addr: ":0"
rotation:
  enabled: false
  interval: 15s
`)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	policy := cfg.RotationPolicy()
	if policy.Enabled {
		t.Fatal("rotation.enabled: false was ignored")
	}
	if policy.Reason != "config" {
		t.Fatalf("reason = %q, want config", policy.Reason)
	}
	if policy.Interval != 15*time.Second {
		t.Fatalf("interval = %s, want 15s", policy.Interval)
	}
	if got, want := policy.Status()["summary"], "disabled (config)"; got != want {
		t.Fatalf("summary = %v, want %v", got, want)
	}
}

// TestHoneypotAndDebugForceRotationOff is acceptance criteria 2 and 5a: an
// exempt instance must not have rotation on, and must say which exemption.
func TestHoneypotAndDebugForceRotationOff(t *testing.T) {
	enabled := true
	off := RotationPolicy{Enabled: true, Interval: DefaultRotationInterval}

	honeypot := off.WithOverrides(RotationOverrides{Honeypot: true})
	if honeypot.Enabled {
		t.Fatal("a honeypot instance has rotation enabled; a decoy that rotates is a rumour (#74)")
	}
	if got, want := honeypot.Summary(), "disabled (honeypot)"; got != want {
		t.Fatalf("honeypot summary = %q, want %q", got, want)
	}

	debug := off.WithOverrides(RotationOverrides{Debug: true})
	if debug.Enabled {
		t.Fatal("a debug session has rotation enabled; the second observation would be of a different system")
	}
	if got, want := debug.Summary(), "disabled (debug)"; got != want {
		t.Fatalf("debug summary = %q, want %q", got, want)
	}

	// A honeypot that is also debug keeps the more specific reason.
	if got, want := off.WithOverrides(RotationOverrides{Honeypot: true, Debug: true}).Reason, "honeypot"; got != want {
		t.Fatalf("reason = %q, want %q", got, want)
	}

	// An explicit --rotate=false is the operator's word, over a file that says on.
	cfg := &Config{Rotation: RotationConfig{Enabled: &enabled}}
	flagOff := cfg.ResolveRotation().WithOverrides(RotationOverrides{Rotate: boolPtr(false)})
	if flagOff.Enabled || flagOff.Reason != "flag" {
		t.Fatalf("--rotate=false ignored: %+v", flagOff)
	}

	// An absent --rotate must not override the file.
	cfgOff, err := writeRotationConfig(t, "rotation:\n  enabled: false\n")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfgOff.ResolveRotation().WithOverrides(RotationOverrides{}).Enabled {
		t.Fatal("an absent --rotate overrode rotation.enabled: false")
	}

	// An explicit --rotate=true wins over the file.
	if !cfgOff.ResolveRotation().WithOverrides(RotationOverrides{Rotate: boolPtr(true)}).Enabled {
		t.Fatal("--rotate=true did not override rotation.enabled: false")
	}
}

func TestRotationRejectsAnImpossibleInterval(t *testing.T) {
	if _, err := writeRotationConfig(t, "rotation:\n  interval: -5s\n"); err == nil {
		t.Fatal("a negative rotation interval was accepted")
	}
	if _, err := writeRotationConfig(t, "rotation:\n  interval: 200ms\n"); err == nil {
		t.Fatal("a sub-second rotation interval was accepted")
	}
}

// TestRotationStatusIsDeclared pins the honesty marker: the policy is declared,
// not served, until the route-preserving swap lands (adhd#74).
func TestRotationStatusIsDeclared(t *testing.T) {
	status := RotationPolicy{Enabled: true, Interval: DefaultRotationInterval}.Status()
	if got := status["state"]; got != "declared" {
		t.Fatalf("state = %v, want declared", got)
	}
	if got := status["interval"]; got != "5s" {
		t.Fatalf("interval = %v, want 5s", got)
	}

	exempt := RotationPolicy{Enabled: false, Reason: "honeypot"}.Status()
	if got := exempt["reason"]; got != "honeypot" {
		t.Fatalf("reason = %v, want honeypot", got)
	}
	if got := exempt["enabled"]; got != false {
		t.Fatalf("enabled = %v, want false", got)
	}
}

func boolPtr(v bool) *bool { return &v }
