package mcpserver

import (
	"testing"

	"github.com/james-gibson/adhd/internal/config"
	"github.com/james-gibson/adhd/internal/lights"
)

// TestStatusPublishesTheRotationDecision is acceptance criterion 2: an exempt
// instance says so in status instead of leaving a stable surface to inference.
func TestStatusPublishesTheRotationDecision(t *testing.T) {
	server := NewServer(config.MCPServerConfig{Enabled: true}, lights.NewCluster())

	// A server that has not been told otherwise runs the default policy.
	rotation := statusMap(t, server)["rotation"].(map[string]interface{})
	if rotation["enabled"] != true {
		t.Fatalf("default rotation = %v, want enabled", rotation["enabled"])
	}
	if got := rotation["summary"]; got != "enabled (declared)" {
		t.Fatalf("summary = %v, want \"enabled (declared)\"", got)
	}

	server.SetRotationPolicy(config.RotationPolicy{
		Enabled:  false,
		Interval: config.DefaultRotationInterval,
		Reason:   "honeypot",
	})
	rotation = statusMap(t, server)["rotation"].(map[string]interface{})
	if rotation["enabled"] != false {
		t.Fatalf("honeypot rotation = %v, want disabled", rotation["enabled"])
	}
	if got := rotation["summary"]; got != "disabled (honeypot)" {
		t.Fatalf("summary = %v, want \"disabled (honeypot)\"", got)
	}
	if got := rotation["reason"]; got != "honeypot" {
		t.Fatalf("reason = %v, want honeypot", got)
	}
}

// TestAttachCarriesTheRotationPolicy is the wiring the flags rely on: main
// resolves once, Attach hands the result to every server the process starts.
func TestAttachCarriesTheRotationPolicy(t *testing.T) {
	server := NewServer(config.MCPServerConfig{Enabled: true}, lights.NewCluster())
	cfg := &config.Config{}
	cfg.SetRotationPolicy(config.RotationPolicy{
		Enabled:  false,
		Interval: config.DefaultRotationInterval,
		Reason:   "debug",
	})
	if err := Attach(server, cfg); err != nil {
		t.Fatalf("Attach: %v", err)
	}

	rotation := statusMap(t, server)["rotation"].(map[string]interface{})
	if got := rotation["summary"]; got != "disabled (debug)" {
		t.Fatalf("summary = %v, want \"disabled (debug)\"", got)
	}
}

// statusMap calls the status handler as an unentitled caller would see it.
func statusMap(t *testing.T, server *Server) map[string]interface{} {
	t.Helper()
	out, ok := server.handleStatus(capRead).(map[string]interface{})
	if !ok {
		t.Fatalf("handleStatus returned %T", server.handleStatus(capRead))
	}
	return out
}
