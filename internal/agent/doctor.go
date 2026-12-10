package agent

// Check is one doctor finding an adapter reports (REQ-CL-8). Status is
// "ok", "warn", "FAIL" or "info".
type Check struct {
	Name, Status, Evidence string
}

// Doctor is the optional side of an adapter that reports, beyond its hook
// files (HookInstaller), what decides whether its hooks run at all, whether
// its session registry can be read, and the agent's own notifications —
// another notification source, reported as information (S-5).
type Doctor interface {
	Doctor() []Check
}
