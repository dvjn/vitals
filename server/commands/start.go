package commands

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"go.laravel.com/console"
)

// Start runs all of vitals in one process tree, for a single container: the
// roles that may also run one per container.
type Start struct {
	migrate bool
}

func (*Start) Name() string { return "start" }
func (*Start) Description() string {
	return "Migrate, then run the server, a queue worker and the scheduler until one stops"
}
func (*Start) LongRunning() bool    { return true }
func (*Start) Signals() []os.Signal { return console.ShutdownSignals() }

func (s *Start) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&s.migrate, "migrate", true, "Run the pending migrations first")
}

// Run starts each role as a child process, so each shuts down gracefully on
// its own: the server finishes its requests, and the worker's jobs hand back
// their work. When one ends, the rest are stopped too and the command fails,
// so the container's restart policy brings them back together.
func (s *Start) Run(ctx context.Context, c *console.Console) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if s.migrate {
		told, err := supervise(self, c.Signals, []string{"migrate", "--force"})
		if told {
			return nil
		}
		if err != nil && !errors.Is(err, errExited) {
			return err
		}
	}
	_, err = supervise(self, c.Signals,
		[]string{"serve"},
		// Room for several jobs, so a long import doesn't hold up the others.
		[]string{"queue:work", "--concurrency=4"},
		[]string{"schedule:work"},
	)
	return err
}

// errExited is a command that ended by itself, without failing.
var errExited = errors.New("exited")

// supervise runs self with each of the commands, side by side, until one
// ends or a signal comes, then stops the rest and waits for them. It returns
// whether a signal came first, and if none did, how the first one ended.
func supervise(self string, signals <-chan os.Signal, commands ...[]string) (told bool, err error) {
	type exit struct {
		command string
		err     error
	}
	exited := make(chan exit, len(commands))
	var running []*exec.Cmd
	stop := func() {
		for _, p := range running {
			_ = p.Process.Signal(syscall.SIGTERM)
		}
	}

	for _, args := range commands {
		p := exec.Command(self, args...)
		p.Stdout, p.Stderr = os.Stdout, os.Stderr
		// In a group of its own, Ctrl+C reaches it only through stop. A
		// second signal ends a role at once, before its jobs hand back
		// their work.
		p.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if startErr := p.Start(); startErr != nil {
			err = fmt.Errorf("%s: %w", args[0], startErr)
			stop()
			break
		}
		running = append(running, p)
		go func() { exited <- exit{args[0], p.Wait()} }()
	}

	for left := len(running); left > 0; {
		select {
		case <-signals:
			// Sent again, it ends them at once, as it does each role alone.
			told = told || err == nil
			stop()
		case e := <-exited:
			left--
			// Only the first to end stops the others, so each is told once.
			if !told && err == nil {
				err = fmt.Errorf("%s: %w", e.command, cmp.Or(e.err, errExited))
				stop()
			}
		}
	}
	return told, err
}
