package config

import "time"

// RotationConfig is the `rotation:` block (adhd#74).
//
// Rotation is the intended default: a surface that moves is expensive to map,
// so an instance rotates unless it says otherwise. The exemption matters more
// than the default, though — a decoy that rotates is a rumour (the contact
// lands on a node that no longer exists) and a debug session needs the same
// surface twice — so the resolved policy carries a reason and is published in
// adhd.status rather than inferred (see RotationPolicy.Status).
type RotationConfig struct {
	// Enabled is a pointer so an omitted block still rotates. `enabled: false`
	// is the only way a config file turns rotation off; a plain bool could not
	// tell "absent" from "off".
	Enabled *bool `yaml:"enabled,omitempty"`
	// Interval is the width of one rotation generation. Zero means one public
	// tick (DefaultRotationInterval); the handoff is a one-tick slide, so an
	// interval that is not a whole number of ticks cannot be in phase with a
	// peer and is refused.
	Interval time.Duration `yaml:"interval,omitempty"`
}

// DefaultRotationInterval is one public tick — mcpserver.PublicTickSeconds.
// It is repeated here because config is imported by mcpserver, not the other
// way round, and the default has to exist before a server does.
const DefaultRotationInterval = 5 * time.Second

// RotationPolicy is the resolved rotation decision: whether the surface is
// meant to move, how wide a generation is, and — when it is off — why.
//
// It is the policy, not the mechanism. The route-preserving swap behind it is
// tracked in adhd#74; Status() says `declared` so a reported policy is never
// mistaken for a running rotation.
type RotationPolicy struct {
	Enabled  bool
	Interval time.Duration
	// Reason is empty when enabled, otherwise where the exemption came from:
	// "honeypot", "debug", "flag" or "config".
	Reason string
}

// RotationOverrides are the command-line decisions, applied over the config.
// Rotate is nil when --rotate was not given: an absent flag must not override
// `rotation.enabled: false` in a file.
type RotationOverrides struct {
	Honeypot bool
	Debug    bool
	Rotate   *bool
}

// ResolveRotation reads the policy from the config alone.
func (c *Config) ResolveRotation() RotationPolicy {
	policy := RotationPolicy{
		Enabled:  true,
		Interval: c.Rotation.Interval,
	}
	if policy.Interval <= 0 {
		policy.Interval = DefaultRotationInterval
	}
	if c.Rotation.Enabled != nil && !*c.Rotation.Enabled {
		policy.Enabled = false
		policy.Reason = "config"
	}
	return policy
}

// WithOverrides applies the command-line decisions. The exemptions win in the
// order the issue states them: a honeypot is never rotating, a debug session is
// never rotating, and an explicit --rotate is the operator's word over the file.
func (p RotationPolicy) WithOverrides(o RotationOverrides) RotationPolicy {
	switch {
	case o.Honeypot:
		p.Enabled, p.Reason = false, "honeypot"
	case o.Debug:
		p.Enabled, p.Reason = false, "debug"
	case o.Rotate != nil && !*o.Rotate:
		p.Enabled, p.Reason = false, "flag"
	case o.Rotate != nil && *o.Rotate:
		p.Enabled, p.Reason = true, ""
	}
	return p
}

// SetRotationPolicy records the process-resolved policy, so every server this
// process starts reports the same decision and the exemptions are not lost on
// the way from the flags to the status tool.
func (c *Config) SetRotationPolicy(p RotationPolicy) {
	c.rotationPolicy = &p
}

// RotationPolicy returns the resolved policy: the one set by the process, or the
// config-only resolution when nothing has been applied yet.
func (c *Config) RotationPolicy() RotationPolicy {
	if c.rotationPolicy != nil {
		return *c.rotationPolicy
	}
	return c.ResolveRotation()
}

// Summary is the one-line form adhd.status reports: "disabled (honeypot)" is
// the sentence the acceptance criteria ask for.
func (p RotationPolicy) Summary() string {
	if p.Enabled {
		return "enabled (declared)"
	}
	if p.Reason == "" {
		return "disabled"
	}
	return "disabled (" + p.Reason + ")"
}

// Status is the adhd.status payload. `state` is `declared` until the swap behind
// the policy lands (adhd#74): a stable surface must be visibly declared, never
// inferred from silence.
func (p RotationPolicy) Status() map[string]interface{} {
	interval := p.Interval
	if interval <= 0 {
		interval = DefaultRotationInterval
	}
	out := map[string]interface{}{
		"enabled":  p.Enabled,
		"interval": interval.String(),
		"summary":  p.Summary(),
		"state":    "declared",
	}
	if p.Reason != "" {
		out["reason"] = p.Reason
	}
	return out
}
