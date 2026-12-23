package upload_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSFTPDestination(t *testing.T) {
	bin := mockSSHpass(t)

	hosts := []struct{ name, host, want string }{
		{"bare IPv6", "2001:db8::10", "test@[2001:db8::10]"},
		{"bracketed IPv6", "[2001:db8::10]", "test@[2001:db8::10]"},
		{"IPv4", "192.0.2.1", "test@192.0.2.1"},
		{"DNS name", "sftp.example.org", "test@sftp.example.org"},
		{"single label", "db", "test@db"},
		{"default host", "", "test@sftp.access.redhat.com"},
	}
	modes := []struct{ name, proxyEnv, wantProxy string }{
		{"direct", "", ""},
		{"HTTP", "http_proxy=http://proxy.example.org:3128", "nc"},
		{"HTTPS", "https_proxy=https://proxy.example.org:3129", "https-proxy-connect-util"},
	}

	for _, mode := range modes {
		for _, tc := range hosts {
			t.Run(mode.name+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				capture := filepath.Join(t.TempDir(), "sshpass.args")
				cmd := exec.CommandContext(t.Context(), "bash", "../../build/bin/upload")
				cmd.Env = []string{
					"PATH=" + bin, "CAPTURE=" + capture,
					"username=test", "password=dummy", "caseid=123",
					"FILENAME_PREFIX=must-gather",
					"must_gather_output=" + t.TempDir(),
					"must_gather_upload=" + t.TempDir(),
				}
				if tc.host != "" {
					cmd.Env = append(cmd.Env, "host="+tc.host)
				}
				if mode.proxyEnv != "" {
					cmd.Env = append(cmd.Env, mode.proxyEnv)
				}
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("upload failed: %v\n%s", err, out)
				}

				raw, err := os.ReadFile(capture)
				if err != nil {
					t.Fatalf("reading mocked sshpass arguments: %v", err)
				}
				args := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
				if got := args[len(args)-1]; got != tc.want {
					t.Errorf("SFTP destination = %q, want %q", got, tc.want)
				}
				var proxy string
				for _, arg := range args {
					if command, ok := strings.CutPrefix(arg, "-o ProxyCommand "); ok {
						proxy, _, _ = strings.Cut(command, " ")
					}
				}
				if proxy != mode.wantProxy {
					t.Errorf("proxy command = %q, want %q", proxy, mode.wantProxy)
				}
			})
		}
	}
}

// mockSSHpass builds a private PATH so the uploader cannot fall through to
// the machine's real sshpass or sftp. Each subtest supplies its own CAPTURE.
func mockSSHpass(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	for _, tool := range []string{"date", "tar", "gzip", "grep", "sed", "cut", "rm"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(bin, tool)); err != nil {
			t.Fatal(err)
		}
	}

	const stub = `#!/bin/sh
set -eu
[ "$1" = "-e" ] && [ "$2" = "sftp" ] || exit 1
printf '%s\n' "$@" > "$CAPTURE"
`
	path := filepath.Join(bin, "sshpass")
	if err := os.WriteFile(path, []byte(stub), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return bin
}
