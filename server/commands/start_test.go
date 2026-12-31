package commands

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.laravel.com/console"
)

// The test binary stands in for the app's own: started by Start, it plays the
// role it's asked for and writes what happens to it to a file.
func TestMain(m *testing.M) {
	if log := os.Getenv("START_TEST_LOG"); log != "" {
		os.Exit(playRole(log, strings.Join(os.Args[1:], " ")))
	}
	os.Exit(m.Run())
}

func playRole(log, command string) int {
	note := func(what string) {
		file, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			panic(err)
		}
		defer file.Close()
		fmt.Fprintf(file, "%s: %s\n", command, what)
	}
	told := make(chan os.Signal, 1)
	signal.Notify(told, syscall.SIGTERM)
	note("started")
	switch name, _, _ := strings.Cut(command, " "); os.Getenv("START_TEST_FAILS") {
	case name:
		return 3
	default:
		if name == "migrate" {
			note("done")
			return 0
		}
	}
	<-told
	// As the framework's commands, a second signal ends the process at once.
	signal.Reset(syscall.SIGTERM)
	if strings.HasPrefix(command, "queue:work") {
		time.Sleep(300 * time.Millisecond)
	}
	note("stopped")
	return 0
}

type started struct {
	t       *testing.T
	log     string
	signals chan os.Signal
	done    chan error
}

func start(t *testing.T, command Start) *started {
	t.Helper()
	s := &started{t: t, log: filepath.Join(t.TempDir(), "log"), signals: make(chan os.Signal, 1), done: make(chan error, 1)}
	t.Setenv("START_TEST_LOG", s.log)
	c := console.New(nil, t.Output(), t.Output())
	c.Signals = s.signals
	go func() { s.done <- command.Run(t.Context(), c) }()
	return s
}

func (s *started) lines() string {
	data, _ := os.ReadFile(s.log)
	return string(data)
}

func (s *started) waitFor(lines ...string) {
	s.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if s.has(lines...) {
			return
		}
	}
	s.t.Fatalf("no %q in:\n%s", lines, s.lines())
}

func (s *started) has(lines ...string) bool {
	log := s.lines()
	for _, line := range lines {
		if !strings.Contains(log, line+"\n") {
			return false
		}
	}
	return true
}

func (s *started) result() error {
	s.t.Helper()
	select {
	case err := <-s.done:
		return err
	case <-time.After(10 * time.Second):
		s.t.Fatal("still running")
		return nil
	}
}

var (
	rolesStarted = []string{"serve: started", "queue:work --concurrency=4: started", "schedule:work: started"}
	rolesStopped = []string{"serve: stopped", "queue:work --concurrency=4: stopped", "schedule:work: stopped"}
)

func TestStartMigratesThenRunsEveryRoleUntilToldToStop(t *testing.T) {
	s := start(t, Start{migrate: true})
	s.waitFor(rolesStarted...)
	if !strings.HasPrefix(s.lines(), "migrate --force: started\nmigrate --force: done\n") {
		t.Errorf("the migrations didn't run first:\n%s", s.lines())
	}

	s.signals <- syscall.SIGTERM
	if err := s.result(); err != nil {
		t.Errorf("told to stop, start failed: %v", err)
	}
	if !s.has(rolesStopped...) {
		t.Errorf("a role had no time to stop:\n%s", s.lines())
	}
}

func TestStartStopsTheOtherRolesAndFailsWhenOneFails(t *testing.T) {
	t.Setenv("START_TEST_FAILS", "schedule:work")
	s := start(t, Start{})

	err := s.result()
	if exit, ok := errors.AsType[*exec.ExitError](err); !ok || exit.ExitCode() != 3 || !strings.HasPrefix(err.Error(), "schedule:work: ") {
		t.Errorf("start returned %v, want schedule:work's failure", err)
	}
	if strings.Contains(s.lines(), "migrate") {
		t.Errorf("it migrated with migrate off:\n%s", s.lines())
	}
}

func TestStartRunsNothingWhenTheMigrationsFail(t *testing.T) {
	t.Setenv("START_TEST_FAILS", "migrate")
	s := start(t, Start{migrate: true})

	if err := s.result(); err == nil || !strings.HasPrefix(err.Error(), "migrate: ") {
		t.Errorf("start returned %v, want migrate's failure", err)
	}
	if got := s.lines(); got != "migrate --force: started\n" {
		t.Errorf("more ran than the migrations:\n%s", got)
	}
}
