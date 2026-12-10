package notify

import (
	"maps"
	"slices"
	"strings"

	"github.com/SteveVitali/claude-beckon/internal/doctor"
)

// LinuxStep is the notifier's step on Linux (REQ-CL-7 step 5, REQ-CL-8,
// REQ-CL-9). Nothing is installed: banners go to the desktop's notification
// server over the session bus. Uninstall closes the daemon's banners (the ids
// it keeps); doctor reports the server, whether it has actions (a click
// works), and notify-send, degraded mode's adapter (REQ-AR-10).
type LinuxStep struct {
	// Adapter is notifier.linux: "dbus" or "notify-send".
	Adapter string
	// Bus is the session bus address; NotifySend the discovered notify-send
	// ("" when there is none); IDFile the daemon's banner ids.
	Bus        string
	NotifySend string
	IDFile     string
	// AppArmor is NotifySend.AppArmor: "/" in production.
	AppArmor string
}

var _ doctor.Step = LinuxStep{}

// Name is the step's heading.
func (LinuxStep) Name() string { return "notifier" }

// Install has nothing to put in place.
func (s LinuxStep) Install(doctor.Options) doctor.Result {
	text := "nothing to install: banners go to the desktop's notification server over D-Bus"
	if s.Adapter == "notify-send" {
		text = "nothing to install: banners are posted with notify-send"
	}
	return doctor.Result{Step: s.Name(), Actions: []doctor.Action{{Outcome: doctor.Info, Text: text}}}
}

// Uninstall closes the banners the daemon posted over D-Bus (REQ-CL-9).
// notify-send's cannot be closed.
func (s LinuxStep) Uninstall(o doctor.Options) doctor.Result {
	res := doctor.Result{Step: s.Name()}
	act := func(out doctor.Outcome, text string) {
		res.Actions = append(res.Actions, doctor.Action{Outcome: out, Text: text})
	}
	ids := ReadIDs(s.IDFile)
	switch {
	case len(ids) == 0:
		act(doctor.Unchanged, "no banner of beckon's is known to be showing")
		return res
	case o.DryRun:
		live, err := LiveIDs(s.Bus, s.IDFile)
		if err != nil {
			act(doctor.Failed, "close beckon's banners: "+err.Error())
		}
		for _, k := range slices.Sorted(maps.Keys(live)) {
			act(doctor.Changed, "would close banner "+k)
		}
		if err == nil && len(live) == 0 {
			act(doctor.Unchanged, "the kept banner ids are an earlier notification server's: nothing to close")
		}
		return res
	}
	closed, err := CloseIDs(s.Bus, s.IDFile)
	for _, k := range closed {
		act(doctor.Changed, "closed banner "+k)
	}
	if err == nil && len(closed) == 0 {
		act(doctor.Unchanged, "the kept banner ids are an earlier notification server's: nothing to close")
	}
	if err != nil {
		act(doctor.Failed, "close beckon's banners: "+err.Error())
	}
	return res
}

// Check is doctor's notifier section on Linux.
func (s LinuxStep) Check() []doctor.Finding {
	f := func(check string, st doctor.Status, ev string) doctor.Finding {
		return doctor.Finding{Check: "notifier" + check, Status: st, Evidence: ev}
	}
	var out []doctor.Finding
	ns := &NotifySend{Path: s.NotifySend, AppArmor: s.AppArmor}
	nsFinding := func(check string, missing doctor.Status, missingText string) doctor.Finding {
		switch v := ns.Version(); {
		case s.NotifySend == "":
			return f(check, missing, missingText)
		case ns.Confined():
			return f(check, doctor.Warn, "notify-send "+orNone(v)+" at "+s.NotifySend+": "+ProblemConfinedNotifySend+
				"; to allow it, add to /etc/apparmor.d/local/notify-send: dbus (send) bus=session "+
				"path=/org/freedesktop/Notifications interface=org.freedesktop.Notifications member=GetCapabilities, "+
				"and dbus (receive) bus=session path=/org/freedesktop/Notifications "+
				"interface=org.freedesktop.Notifications member={ActionInvoked,NotificationClosed},")
		case !ns.Actions():
			return f(check, doctor.Warn, "notify-send "+orNone(v)+" at "+s.NotifySend+": "+ProblemOldNotifySend+
				" (libnotify 0.7.10 or later has them)")
		default:
			return f(check, doctor.OK, "notify-send "+v+" at "+s.NotifySend+", with click actions")
		}
	}
	if s.Adapter == "notify-send" {
		out = append(out, nsFinding("", doctor.Fail, "notifier.linux is notify-send, which is not installed: "+
			"nothing is posted (install libnotify-bin or libnotify)"))
	} else {
		d := &DBus{Addr: s.Bus}
		defer d.Close()
		info, err := d.ServerInfo()
		if err != nil {
			return append(out, f("", doctor.Fail, "cannot reach the notification server on the session bus: "+err.Error()),
				nsFinding(" fallback", doctor.Warn, "notify-send is not installed: while the daemon is down nothing is posted"))
		}
		out = append(out, f("", doctor.OK, "D-Bus "+NotifyName+": "+strings.Join(info, " ")))
		if caps, _ := d.Capabilities(); slices.Contains(caps, "actions") {
			out = append(out, f(" actions", doctor.OK, "the server has actions: a click brings you to the session"))
		} else {
			out = append(out, f(" actions", doctor.Warn, ProblemNoActions))
		}
		out = append(out, nsFinding(" fallback", doctor.Warn,
			"notify-send is not installed: while the daemon is down nothing is posted (install libnotify-bin or libnotify)"))
	}
	return out
}
