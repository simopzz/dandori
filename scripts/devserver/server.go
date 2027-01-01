package devserver

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"
)

// StartServer returns once a server at `addr`, which must be free, has played the dev
// story afresh. The rule-based model answers every Run, whatever .env says, and no
// telemetry leaves.
func StartServer(addr string) (stop func(), err error) {
	free, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("the seeded server needs %s: %w", addr, err)
	}
	if err := free.Close(); err != nil {
		return nil, err
	}

	cmd := exec.Command("scripts/dev.sh")
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(v string) bool {
		name, _, _ := strings.Cut(v, "=")
		return strings.HasPrefix(name, "DANDORI_DEV_") || name == "DANDORI_DEMO_KITCHENS" || strings.HasPrefix(name, "OTEL_")
	}), "DANDORI_DEV_ADDR="+addr, "DANDORI_DEV_SEED=story", "DANDORI_LLM=rules")
	// A group of its own: the script's go run starts the server as a child, which a
	// signal to the script alone would leave going.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = w, w
	err = cmd.Start()
	_ = w.Close()
	if err != nil {
		return nil, errors.Join(err, out.Close())
	}

	seeded, ended := make(chan struct{}), make(chan struct{})
	var last []string
	go func() {
		defer close(ended)
		waiting := true
		for r := bufio.NewReader(out); ; {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if waiting && strings.Contains(line, `msg="the dev story is seeded"`) {
				waiting = false
				close(seeded)
			}
			last = append(last[max(0, len(last)-9):], line)
		}
	}()
	interrupted := make(chan os.Signal, 1)
	stop = func() {
		// Else its handler, with no server left to stop, could exit before another's has.
		signal.Stop(interrupted)
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		select {
		case <-ended:
		case <-time.After(10 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-ended
		}
		_ = cmd.Wait()
		_ = out.Close()
	}
	// Ctrl-C reaches this process only, as the server's group is another.
	signal.Notify(interrupted, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-interrupted
		stop()
		os.Exit(1)
	}()
	select {
	case <-seeded:
		return stop, nil
	case <-ended:
		stop()
		return nil, fmt.Errorf("the seeded server ended before it was ready:\n%s", strings.Join(last, ""))
	case <-time.After(5 * time.Minute):
		stop()
		return nil, fmt.Errorf("the dev story wasn't seeded in 5 minutes:\n%s", strings.Join(last, ""))
	}
}
