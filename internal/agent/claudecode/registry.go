package claudecode

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SteveVitali/claude-beckon/internal/agent"
)

// RegistryDir is where Claude Code keeps one record per live process:
// <config dir>/sessions/<pid>.json (Appendix D "Registry").
func RegistryDir(configDir string) string { return filepath.Join(configDir, "sessions") }

// registryRecord is the part of a registry record the engine reads. The
// surface is undocumented, so every field is optional and anything else is
// ignored (REQ-ST-6).
type registryRecord struct {
	PID             int     `json:"pid"`
	SessionID       string  `json:"sessionId"`
	Cwd             string  `json:"cwd"`
	ProcStart       string  `json:"procStart"`
	StartedAt       int64   `json:"startedAt"`
	Version         string  `json:"version"`
	Kind            string  `json:"kind"`
	Entrypoint      string  `json:"entrypoint"`
	JobID           string  `json:"jobId"`
	Name            string  `json:"name"`
	Status          *string `json:"status"`
	WaitingFor      *string `json:"waitingFor"`
	StatusUpdatedAt int64   `json:"statusUpdatedAt"`
}

// procStartLayout is the registry's procStart: ps's lstart, rendered in UTC
// ("Wed Dec  9 16:00:07 2026"; checked 2026-12-09 against `TZ=UTC ps -o
// lstart=` and startedAt on 21 live records of 2.1.332–2.1.340).
const procStartLayout = "Mon Jan _2 15:04:05 2006"

// procStartSlack is how far procStart may sit from startedAt (the session's
// own start, a little after the process's).
const procStartSlack = time.Hour

var statuses = map[string]agent.SessionStatus{
	"busy": agent.StatusBusy, "idle": agent.StatusIdle, "waiting": agent.StatusWaiting, "shell": agent.StatusShell,
}

// waitReasons maps waitingFor to a block kind (§2.4 registry waiting row);
// anything else is a dialog (REQ-ST-11).
var waitReasons = map[string]agent.BlockKind{
	"permission prompt": agent.BlockPermission,
	"input needed":      agent.BlockQuestion,
	"sandbox request":   agent.BlockPermission,
	"dialog open":       agent.BlockDialog,
	"worker request":    agent.BlockDialog,
}

type cachedRecord struct {
	mod  time.Time
	size int64
	obs  agent.Observation
	ok   bool
}

// PollSessions reads the registry of config dir dir (REQ-A-4). A file is
// re-read only when its size or mtime changed; mtime never orders readings,
// statusUpdatedAt does (REQ-AR-13). A missing or unreadable registry is a
// PollError with Unavailable set; unreadable records are skipped and counted.
func (a *Adapter) PollSessions(dir string) ([]agent.Observation, error) {
	reg := RegistryDir(dir)
	des, err := os.ReadDir(reg)
	if err != nil {
		return nil, &agent.PollError{Source: agent.FromRegistry, Dir: dir, Unavailable: true, Err: err}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.registry == nil {
		a.registry = map[string]cachedRecord{}
	}
	profile := profileOf(dir)
	seen := map[string]bool{}
	var out []agent.Observation
	var errs []error
	for _, de := range des {
		name := de.Name()
		if !strings.HasSuffix(name, ".json") || !de.Type().IsRegular() {
			continue
		}
		path := filepath.Join(reg, name)
		seen[path] = true
		fi, err := de.Info()
		if err != nil {
			continue // removed since the listing: the process exited
		}
		c, hit := a.registry[path]
		if !hit || !c.mod.Equal(fi.ModTime()) || c.size != fi.Size() {
			c = cachedRecord{mod: fi.ModTime(), size: fi.Size()}
			b, err := os.ReadFile(path)
			if err == nil {
				c.obs, err = parseRegistry(b, dir)
			}
			if c.ok = err == nil; !c.ok {
				errs = append(errs, fmt.Errorf("%s: %w", name, err))
			}
			c.obs.Profile = profile
			a.registry[path] = c
		} else if !c.ok {
			errs = append(errs, fmt.Errorf("%s: unreadable record", name))
		}
		if c.ok {
			out = append(out, c.obs)
		}
	}
	for path := range a.registry {
		if strings.HasPrefix(path, reg+string(filepath.Separator)) && !seen[path] {
			delete(a.registry, path)
		}
	}
	if len(errs) > 0 {
		return out, &agent.PollError{Source: agent.FromRegistry, Dir: dir, Skipped: len(errs), Err: errors.Join(errs...)}
	}
	return out, nil
}

// parseRegistry turns one registry record into an Observation.
func parseRegistry(b []byte, dir string) (agent.Observation, error) {
	var r registryRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return agent.Observation{}, err
	}
	if r.PID <= 0 {
		return agent.Observation{}, errors.New("record without a pid")
	}
	o := agent.Observation{
		Agent:   ID,
		Source:  agent.FromRegistry,
		Session: agent.SessionRef{ConfigDir: dir, PID: r.PID, SessionID: r.SessionID},
		Status:  agent.StatusUnknown,
		Cwd:     r.Cwd,
		Name:    r.Name,
		Version: r.Version,
		Job:     r.JobID,
	}
	o.Session.Start = procStart(r.ProcStart, r.StartedAt)
	if r.StatusUpdatedAt > 0 {
		o.UpdatedAt = time.UnixMilli(r.StatusUpdatedAt).UTC()
	}
	o.SessionKind = registryKind(r.Kind, r.Entrypoint)
	if r.Status != nil {
		if s, ok := statuses[*r.Status]; ok {
			o.Status = s
		} else {
			o.Unknown = true
		}
	}
	if o.Status == agent.StatusWaiting {
		o.Block = waitBlock(r.WaitingFor, &o.Unknown)
	}
	return o, nil
}

// registryKind applies REQ-ST-1 to a registry record.
func registryKind(kind, entry string) agent.SessionKind {
	switch {
	case kind == "bg" || kind == "background":
		return agent.Background
	case entry == "sdk-cli":
		return agent.Headless
	}
	return agent.Interactive
}

func waitBlock(reason *string, unknown *bool) agent.BlockKind {
	if reason == nil {
		return agent.BlockDialog
	}
	if b, ok := waitReasons[*reason]; ok {
		return b
	}
	*unknown = true
	return agent.BlockDialog
}

// procStart reads the process start time (REQ-AR-13). It is UTC; should a
// version render it in local time instead, startedAt tells the two apart.
// Unreadable is zero: the engine then matches the record by pid.
func procStart(v string, startedAt int64) time.Time {
	v = strings.TrimSpace(v)
	utc, err := time.ParseInLocation(procStartLayout, v, time.UTC)
	if err != nil {
		return time.Time{}
	}
	if startedAt > 0 {
		started := time.UnixMilli(startedAt)
		if d := started.Sub(utc).Abs(); d > procStartSlack {
			if local, err := time.ParseInLocation(procStartLayout, v, time.Local); err == nil && started.Sub(local).Abs() <= procStartSlack {
				return local.UTC()
			}
		}
	}
	return utc
}
