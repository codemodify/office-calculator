package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	spec "goframework.io/system-service-spec"
	systemd "goframework.io/system-service-systemd/manage"
)

// fakeManager is a user service the tests install: what was asked of it,
// recorded; none reaches the user's own service manager.
type fakeManager struct {
	spec.Manager
	service spec.Service
	calls   *[]string
	path    string
	fail    error // of Install
}

func (thisRef fakeManager) Service() spec.Service { return thisRef.service }
func (thisRef fakeManager) Install() error {
	*thisRef.calls = append(*thisRef.calls, "install")
	return thisRef.fail
}
func (thisRef fakeManager) Start() error {
	*thisRef.calls = append(*thisRef.calls, "start")
	return nil
}
func (thisRef fakeManager) Uninstall() error {
	*thisRef.calls = append(*thisRef.calls, "uninstall")
	return nil
}
func (thisRef fakeManager) Path() (string, error) { return thisRef.path, nil }

// standIn replaces the service managers and the daemon's check for the
// test, and puts them back at its end.
func standIn(t *testing.T, answering bool, newer func(spec.Service) (spec.Manager, error), opener func(string, spec.Scope) (spec.Manager, error)) {
	oldNew, oldOpen, oldRunning, oldSupports := newManager, openManager, running, supportsIn
	t.Cleanup(func() { newManager, openManager, running, supportsIn = oldNew, oldOpen, oldRunning, oldSupports })
	newManager, openManager = newer, opener
	running = func() bool { return answering }
	supportsIn = every
}

// every is a service manager supporting every feature in every scope.
func every(spec.Scope, spec.Feature) bool { return true }

// install makes the user service the renderers' ensure starts
// (userservice.Starter("office-calculatord")): at every login, restarted
// after a failure but not after exit 3, started now when nothing answers;
// uninstall takes it away.
func TestInstallService(t *testing.T) {
	var calls []string
	var made []spec.Service
	unit := "/home/someone/.config/systemd/user/office-calculatord.service"
	standIn(t, false, func(service spec.Service) (spec.Manager, error) {
		made = append(made, service)
		return fakeManager{service: service, calls: &calls, path: unit}, nil
	}, func(name string, scope spec.Scope) (spec.Manager, error) {
		if name != DaemonName || scope != spec.ScopeUser {
			t.Errorf("opened %q in scope %v", name, scope)
		}
		return fakeManager{calls: &calls, path: unit}, nil
	})

	msg, err := installService("/opt/office calculator/office-calculatord")
	if err != nil {
		t.Fatal(err)
	}
	if len(made) != 1 {
		t.Fatalf("%d services made", len(made))
	}
	made0 := made[0]
	if made0.Name != DaemonName || made0.Executable != "/opt/office calculator/office-calculatord" || made0.Scope != spec.ScopeUser ||
		!made0.StartAtBoot || made0.Restart != spec.RestartOnFailure || !slices.Equal(made0.RestartPreventExitStatus, []int{3}) || made0.Extras != nil {
		t.Fatalf("the service: %+v", made0)
	}
	if strings.Join(calls, "|") != "install|start" || msg != "Installed "+unit+"; office-calculatord starts at every login. Started it now." {
		t.Fatalf("calls %q msg %q", calls, msg)
	}

	calls = nil
	if msg, err := uninstallService(); err != nil || strings.Join(calls, "|") != "uninstall" || msg != "Removed "+unit+". office-calculatord no longer starts at login." {
		t.Fatalf("uninstall: calls %q msg %q err %v", calls, msg, err)
	}

	if _, err := installService("relative/office-calculatord"); err == nil {
		t.Fatal("installed a relative path")
	}
}

// A daemon answering already is left as it is: installed, not started.
func TestInstallServiceWithADaemonRunning(t *testing.T) {
	var calls []string
	standIn(t, true, func(service spec.Service) (spec.Manager, error) {
		return fakeManager{service: service, calls: &calls, path: "/u/office-calculatord.service"}, nil
	}, nil)
	msg, err := installService("/usr/bin/office-calculatord")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(calls, "|") != "install" || !strings.Contains(msg, "is running now, so the service was not started") {
		t.Fatalf("calls %q msg %q", calls, msg)
	}
}

// A manager whose user services are not restarted (the Windows Run key,
// cron's @reboot: manage.SupportsIn says so, goframework R173) is asked
// for one without restarts at once, no refused attempt first: it starts at
// login all the same. One that restarts but cannot tell exit statuses
// apart (launchd) gets no RestartPreventExitStatus (R183).
func TestInstallServiceWithoutRestarts(t *testing.T) {
	var calls []string
	var made []spec.Service
	standIn(t, false, func(service spec.Service) (spec.Manager, error) {
		made = append(made, service)
		if service.Restart != spec.RestartNever {
			return nil, spec.Unsupported("Restart", "the Run key", "does not restart a program")
		}
		return fakeManager{service: service, calls: &calls}, nil
	}, nil)
	supportsIn = func(spec.Scope, spec.Feature) bool { return false }
	if _, err := installService("/usr/bin/office-calculatord"); err != nil {
		t.Fatal(err)
	}
	if len(made) != 1 || made[0].Restart != spec.RestartNever || made[0].RestartDelaySec != 0 || made[0].RestartPreventExitStatus != nil ||
		!made[0].StartAtBoot || strings.Join(calls, "|") != "install|start" {
		t.Fatalf("made %+v, calls %q", made, calls)
	}
	made = nil
	supportsIn = func(_ spec.Scope, feature spec.Feature) bool { return feature == spec.FeatureRestartOnFailure }
	standInNew := newManager
	newManager = func(service spec.Service) (spec.Manager, error) {
		made = append(made, service)
		return fakeManager{service: service, calls: &calls}, nil
	}
	defer func() { newManager = standInNew }()
	if _, err := installService("/usr/bin/office-calculatord"); err != nil {
		t.Fatal(err)
	}
	if len(made) != 1 || made[0].Restart != spec.RestartOnFailure || made[0].RestartPreventExitStatus != nil {
		t.Fatalf("restarting, no exit statuses: made %+v", made)
	}

	// another refusal is the error, said
	standIn(t, false, func(spec.Service) (spec.Manager, error) {
		return nil, errors.New("no service manager")
	}, nil)
	if _, err := installService("/usr/bin/office-calculatord"); err == nil || !strings.Contains(err.Error(), "no service manager") {
		t.Fatalf("err %v", err)
	}
}

// Uninstalling with none installed, or no service manager, says so.
func TestUninstallServiceNotInstalled(t *testing.T) {
	for _, refusal := range []error{spec.ErrNotInstalled, spec.ErrUnsupported} {
		standIn(t, false, nil, func(string, spec.Scope) (spec.Manager, error) { return nil, refusal })
		if msg, err := uninstallService(); err != nil || msg != "office-calculatord was not set to start at login." {
			t.Fatalf("%v: msg %q err %v", refusal, msg, err)
		}
	}
}

// The unit systemd would get (rendered, nothing written): the program, at
// login (default.target), restarted on failure after 5 s, not after 3.
func TestTheSystemdUnit(t *testing.T) {
	manager, err := systemd.New(userService("/opt/office calculator/office-calculatord", every))
	if err != nil {
		t.Fatal(err)
	}
	unit, err := manager.Render()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`ExecStart="/opt/office calculator/office-calculatord"`, "Restart=on-failure", "RestartSec=5s",
		"RestartPreventExitStatus=3", "WantedBy=default.target"} {
		if !strings.Contains(string(unit), want) {
			t.Errorf("%q not in the unit:\n%s", want, unit)
		}
	}
}

// Only install and uninstall, alone, are commands; anything else serves.
func TestCommandsAreOnlyThose(t *testing.T) {
	for _, args := range [][]string{nil, {"--version"}, {"install", "now"}, {"serve"}} {
		if command(args) {
			t.Errorf("%q taken as a command", args)
		}
	}
}
