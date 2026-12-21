package gittest

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os/exec"
	"strings"

	"golang.org/x/crypto/ssh"
)

func (s *Server) startSSH() {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		s.tb.Fatalf("gittest: %v", err)
	}
	s.hostKey, err = ssh.NewSignerFromKey(priv)
	if err != nil {
		s.tb.Fatalf("gittest: %v", err)
	}
	cfg := &ssh.ServerConfig{PublicKeyCallback: s.authorize}
	cfg.AddHostKey(s.hostKey)

	s.sshLn, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		s.tb.Fatalf("gittest: %v", err)
	}
	s.tb.Cleanup(func() { _ = s.sshLn.Close() })
	go func() {
		for {
			conn, err := s.sshLn.Accept()
			if err != nil {
				return
			}
			go s.serveSSH(conn, cfg)
		}
	}()
}

// authorize accepts a known key only. Without any required key, no key is known.
func (s *Server) authorize(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.sshKeys {
		if bytes.Equal(k.Marshal(), key.Marshal()) {
			return nil, nil
		}
	}
	return nil, errors.New("unknown key")
}

func (s *Server) serveSSH(nc net.Conn, cfg *ssh.ServerConfig) {
	defer func() { _ = nc.Close() }()
	conn, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	go ssh.DiscardRequests(reqs)
	for nch := range chans {
		if nch.ChannelType() != "session" {
			_ = nch.Reject(ssh.UnknownChannelType, "session only")
			continue
		}
		ch, chReqs, err := nch.Accept()
		if err != nil {
			return
		}
		go s.serveSession(ch, chReqs)
	}
}

func (s *Server) serveSession(ch ssh.Channel, reqs <-chan *ssh.Request) {
	defer func() { _ = ch.Close() }()
	var protocol string
	for req := range reqs {
		switch req.Type {
		case "env":
			var e struct{ Name, Value string }
			if ssh.Unmarshal(req.Payload, &e) == nil && e.Name == "GIT_PROTOCOL" {
				protocol = e.Value
			}
			_ = req.Reply(true, nil)
		case "exec":
			var e struct{ Command string }
			if ssh.Unmarshal(req.Payload, &e) != nil {
				_ = req.Reply(false, nil)
				return
			}
			_ = req.Reply(true, nil)
			status := s.upload(ch, e.Command, protocol)
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
			return
		default:
			_ = req.Reply(false, nil)
		}
	}
}

// upload runs git upload-pack for "git-upload-pack '<path>'" and nothing else.
func (s *Server) upload(ch ssh.Channel, command, protocol string) uint32 {
	verb, arg, _ := strings.Cut(command, " ")
	if verb != "git-upload-pack" && verb != "git upload-pack" {
		_, _ = io.WriteString(ch.Stderr(), "only git-upload-pack is allowed\n")
		return 1
	}
	dir, rest, ok := s.resolve(strings.Trim(arg, " '\""))
	if !ok || rest != "" {
		_, _ = io.WriteString(ch.Stderr(), "repository not found\n")
		return 128
	}
	cmd := exec.Command("git", "upload-pack", "--strict", dir)
	cmd.Env = append(gitEnv(), "GIT_PROTOCOL="+protocol)
	cmd.Stdout, cmd.Stderr = ch, ch.Stderr()
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return 1
	}
	// Not waited for: the client may keep its end open after upload-pack is done.
	go func() { _, _ = io.Copy(stdin, ch); _ = stdin.Close() }()
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return uint32(ee.ExitCode())
		}
		return 1
	}
	return 0
}
