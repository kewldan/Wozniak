package main

import (
	"os"
	"os/signal"
	"syscall"
)

// SIGKILL and SIGSTOP cannot be caught. SIGUSR1 and SIGUSR2 are left alone.
var forwardedSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}

// watchSignals catches the signals that would end jobrun, for its whole run.
//
// A signal that was ignored when jobrun started stays ignored here and in the
// command, so nohup keeps working. The Go runtime resets every caught signal
// to its default action in the command.
//
// SIGPIPE is caught and dropped: a closed stderr then fails the write instead
// of killing jobrun before it runs the command.
func watchSignals() (signals <-chan os.Signal, stop func()) {
	caught := make(chan os.Signal, 4)
	for _, sig := range forwardedSignals {
		if !signal.Ignored(sig) {
			signal.Notify(caught, sig)
		}
	}
	brokenPipes := make(chan os.Signal, 1)
	signal.Notify(brokenPipes, syscall.SIGPIPE)
	return caught, func() {
		signal.Stop(caught)
		signal.Stop(brokenPipes)
	}
}

// forward passes sig to the command. The terminal sends Ctrl+C and Ctrl+\ to
// the whole foreground process group, so the command already has those.
func forward(process *os.Process, sig os.Signal) {
	if (sig == syscall.SIGINT || sig == syscall.SIGQUIT) && inTerminalForeground() {
		return
	}
	_ = process.Signal(sig)
}

func signalExitCode(sig os.Signal) int {
	if number, ok := sig.(syscall.Signal); ok {
		return 128 + int(number)
	}
	return 1
}
