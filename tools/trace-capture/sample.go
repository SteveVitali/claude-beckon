package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// sample is one registry reading, as the Phase 0 sampler wrote it.
type sample struct {
	T               float64  `json:"t"`
	PID             int      `json:"pid"`
	Status          any      `json:"status"`
	WaitingFor      any      `json:"waitingFor"`
	StatusUpdatedAt any      `json:"statusUpdatedAt"`
	Name            any      `json:"name"`
	SessionID       any      `json:"sessionId"`
	Kind            any      `json:"kind"`
	Entrypoint      any      `json:"entrypoint"`
	Children        []string `json:"children"`
}

// sampler logs a session's registry record each time it changes, for
// sessions whose cwd is under root.
type sampler struct {
	dirs     []string
	root     string
	children func(pid int) []string
	last     map[int]string
}

func (s *sampler) poll(now time.Time, out io.Writer) error {
	for _, d := range s.dirs {
		files, _ := filepath.Glob(filepath.Join(d, "sessions", "*.json"))
		for _, f := range files {
			b, err := os.ReadFile(f)
			var r map[string]any
			if err != nil || json.Unmarshal(b, &r) != nil {
				continue
			}
			cwd, _ := r["cwd"].(string)
			pidf, _ := r["pid"].(float64)
			if !strings.HasPrefix(cwd, s.root) || pidf <= 0 {
				continue
			}
			pid := int(pidf)
			rec := sample{PID: pid, Status: r["status"], WaitingFor: r["waitingFor"], StatusUpdatedAt: r["statusUpdatedAt"],
				Name: r["name"], SessionID: r["sessionId"], Kind: r["kind"], Entrypoint: r["entrypoint"], Children: s.children(pid)}
			key, _ := json.Marshal(rec)
			if s.last[pid] == string(key) {
				continue
			}
			s.last[pid] = string(key)
			rec.T = float64(now.UnixMicro()) / 1e6
			line, _ := json.Marshal(rec)
			if _, err := fmt.Fprintf(out, "%s\n", line); err != nil {
				return err
			}
		}
	}
	return nil
}

// pgrepChildren lists a process's children as "name" strings, as the spike did.
func pgrepChildren(pid int) []string {
	out, _ := exec.Command("pgrep", "-lP", strconv.Itoa(pid)).Output()
	kids := []string{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if _, name, ok := strings.Cut(l, " "); ok {
			kids = append(kids, name[:min(len(name), 60)])
		}
	}
	slices.Sort(kids)
	return kids
}

func sampleCmd(args []string) error {
	fs := flag.NewFlagSet("sample", flag.ContinueOnError)
	root := fs.String("root", "/private/tmp/beckon-trace", "only sessions whose cwd is under this dir")
	outPath := fs.String("out", "", "append readings to this file")
	dur := fs.Duration("for", time.Hour, "how long to sample")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *outPath == "" || fs.NArg() == 0 {
		return errors.New("-out and at least one config dir are required")
	}
	out, err := os.OpenFile(*outPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	s := &sampler{dirs: fs.Args(), root: *root, children: pgrepChildren, last: map[int]string{}}
	for end := time.Now().Add(*dur); time.Now().Before(end); time.Sleep(250 * time.Millisecond) {
		if err := s.poll(time.Now(), out); err != nil {
			return err
		}
	}
	return nil
}
