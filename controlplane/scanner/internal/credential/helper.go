package credential

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
)

// Session is the credential setup of one scan. Close removes it.
type Session struct {
	dir    string
	config []string
	env    []string

	closers []func()
	once    sync.Once
}

// GitConfig returns the arguments "-c key=value" for git. They hold no secret.
func (s *Session) GitConfig() []string { return append([]string(nil), s.config...) }

// Env returns the environment entries for git. They hold no secret.
func (s *Session) Env() []string { return append([]string(nil), s.env...) }

// Close stops the helper and the agent and removes the pipe and the socket.
func (s *Session) Close() {
	s.once.Do(func() {
		for i := len(s.closers) - 1; i >= 0; i-- {
			s.closers[i]()
		}
	})
}

// NewToken serves a token to git as the password of x-access-token through a
// credential helper that reads a named pipe in dir. The pipe holds no bytes:
// a writer answers each reader from memory.
func NewToken(dir string, token []byte) (*Session, error) {
	if len(token) == 0 {
		return nil, errors.New("the token is empty")
	}
	if strings.ContainsAny(string(token), "\r\n\x00") {
		return nil, errors.New("the token holds a control character")
	}
	pipe := filepath.Join(dir, "credential.pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		return nil, fmt.Errorf("create the credential pipe: %w", err)
	}
	payload := []byte("username=x-access-token\npassword=" + string(token) + "\n")

	done := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			// Opening for write blocks until a reader opens the pipe.
			f, err := os.OpenFile(pipe, os.O_WRONLY, 0)
			select {
			case <-done:
				if err == nil {
					_ = f.Close()
				}
				return
			default:
			}
			if err != nil {
				return
			}
			_, _ = f.Write(payload)
			_ = f.Close()
		}
	}()

	s := &Session{dir: dir}
	s.closers = append(s.closers, func() {
		close(done)
		// Open a reader so a writer blocked in open returns.
		if r, err := os.OpenFile(pipe, os.O_RDONLY|syscall.O_NONBLOCK, 0); err == nil {
			_ = r.Close()
		}
		<-stopped
		_ = os.Remove(pipe)
	})
	// An empty value resets helpers of any configuration. Git runs the helper
	// through a shell and appends the action to it.
	helper := "!f() { test \"$1\" = get && cat " + shellQuote(pipe) + "; }; f"
	s.config = []string{"-c", "credential.helper=", "-c", "credential.helper=" + helper}
	return s, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
