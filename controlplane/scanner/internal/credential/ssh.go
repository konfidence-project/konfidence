package credential

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// githubHostKeys are the host keys of github.com that ship with Konfidence
// (D-034, D-504). Source: https://api.github.com/meta, "ssh_keys".
var githubHostKeys = []string{
	"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl",
	"ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEmKSENjQEezOmxkZMy7opKgwFB9nkt5YRrYMjNuG5N87uRgg6CLrbo5wAdT/y6v0mKV0U2w0WZ2YB/++Tpockg=",
	"ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABgQCj7ndNxQowgcQnjshcLrqPEiiphnt+VTTvDP6mHBL9j1aNUkY4Ue1gvwnGLVlOhGeYrnZaMgRK6+PKCUXaDbC7qtbW8gIkhL7aGCsOr/C56SJMy/BCZfxd1nWzAOxSDPgVsmerOBYfNqltV9/hWCqBywINIR+5dIg6JTJ72pcEpEjcYgXkE2YEFXV1JHnsKgbLWNlhScqb2UmyRkQyytRLtL+38TGxkxCflmO+5Z8CSSNY7GidjMIZ7Q4zMjA2n1nGrlTDkzwDCsw+wqFPGQA179cnfGWOWRVruj16z6XyvxvjJwbz0wQZ75XK5tKSb7FNyeIEs4TT4jk+S4dhPeAUC5y+bDYirYgM4GC7uEnztnZyaVWQ7B381AK4Qdrwt51ZqExKbQpTUNn+EjqoTwvqNj4kqx5QUCI0ThS/YkOxJCXmPUWZbhjpCg56i+2aB6CmK2JGhn57K5mj0MNdBXA4/WnwH6XoPWJzK5Nyu2zB3nAZp+S5hpQs+p1vN1/wsjk=",
}

// GitHubHostKeys returns the host keys of github.com that ship with Konfidence.
func GitHubHostKeys() []ssh.PublicKey {
	keys := make([]ssh.PublicKey, 0, len(githubHostKeys))
	for _, line := range githubHostKeys {
		key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
		if err != nil {
			panic("credential: the shipped host key does not parse: " + err.Error())
		}
		keys = append(keys, key)
	}
	return keys
}

// SSHTarget names the SSH server that git reaches. Host is "github.com" and
// Port 22 in production. Tests point it at their Git server.
type SSHTarget struct {
	Host     string
	Port     string
	HostKeys []ssh.PublicKey
}

// NewSSHKey serves a private key to git through an in-memory SSH agent on a
// socket in dir, and writes a known-hosts file with the host keys of the
// target. git accepts no other host key. The key never reaches the disk.
func NewSSHKey(dir string, privateKey []byte, target SSHTarget) (*Session, error) {
	if len(target.HostKeys) == 0 {
		return nil, errors.New("no SSH host key to trust")
	}
	raw, err := ssh.ParseRawPrivateKey(privateKey)
	if err != nil {
		// The parser error can quote nothing of the key, but keep it out anyway.
		return nil, errors.New("the SSH key does not parse")
	}
	keyring := agent.NewKeyring()
	if err := keyring.Add(agent.AddedKey{PrivateKey: raw}); err != nil {
		return nil, errors.New("the SSH key does not load into the agent")
	}

	host := target.Host
	if host == "" {
		host = "github.com"
	}
	addr := host
	if target.Port != "" && target.Port != "22" {
		addr = net.JoinHostPort(host, target.Port)
	}
	var known strings.Builder
	for _, k := range target.HostKeys {
		known.WriteString(knownhosts.Line([]string{addr}, k))
		known.WriteByte('\n')
	}
	knownHosts := filepath.Join(dir, "known_hosts")
	if err := os.WriteFile(knownHosts, []byte(known.String()), 0o600); err != nil {
		return nil, fmt.Errorf("write the known hosts: %w", err)
	}

	socket := filepath.Join(dir, "agent.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		return nil, fmt.Errorf("listen on the agent socket: %w", err)
	}
	if err := os.Chmod(socket, 0o600); err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("restrict the agent socket: %w", err)
	}

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				// The agent ends when git closes the socket, so neither error says anything.
				_ = agent.ServeAgent(keyring, conn)
				_ = conn.Close()
			}()
		}
	}()

	s := &Session{dir: dir}
	s.closers = append(s.closers, func() {
		_ = ln.Close()
		<-stopped
		_ = os.Remove(socket)
		_ = os.Remove(knownHosts)
	})
	// StrictHostKeyChecking=yes with a private known-hosts file refuses every
	// key but the shipped ones. The agent is the only identity source.
	sshCommand := strings.Join([]string{
		"ssh", "-F", "/dev/null",
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=yes",
		"-o", "UserKnownHostsFile=" + sshQuote(knownHosts),
		"-o", "GlobalKnownHostsFile=/dev/null",
		"-o", "IdentitiesOnly=no",
		"-o", "IdentityFile=none",
		"-o", "PasswordAuthentication=no",
	}, " ")
	s.env = []string{"SSH_AUTH_SOCK=" + socket, "GIT_SSH_COMMAND=" + sshCommand}
	return s, nil
}

func sshQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
