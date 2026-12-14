package config

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/hcl/v2/hclsimple"
	"github.com/nats-io/nats.go"
	"github.com/urfave/cli/v3"
)

func write(t *testing.T, name, body string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(f, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestClientProfiles(t *testing.T) {
	f := write(t, "client.hcl", `
client "default" {}
client "remote" {
  host     = "10.0.0.5"
  port     = 4000
  username = "u"
  password = "p"
  token    = "t"
  timeout  = seconds(3)
}
client "any" {
  host = "0.0.0.0"
}
client "url" {
  url = "nats://example:1"
}
`)
	for _, tc := range []struct {
		profile, url string
		timeout      time.Duration
	}{
		{"default", "nats://127.0.0.1:3143", DefaultTimeout},
		{"remote", "nats://10.0.0.5:4000", 3 * time.Second},
		{"any", "nats://127.0.0.1:3143", DefaultTimeout},
		{"url", "nats://example:1", DefaultTimeout},
	} {
		c, err := NewClientConfig(ClientFileOption(f), ClientProfileOpts(tc.profile))
		if err != nil {
			t.Fatalf("%s: %v", tc.profile, err)
		}
		if c.Url != tc.url || c.Timeout != tc.timeout {
			t.Errorf("%s: url %s timeout %s", tc.profile, c.Url, c.Timeout)
		}
	}

	c, _ := NewClientConfig(ClientFileOption(f), ClientProfileOpts("remote"))
	var o nats.Options
	if err := c.Options()(&o); err != nil {
		t.Fatal(err)
	}
	if o.Url != c.Url || o.User != "u" || o.Password != "p" || o.Token != "t" || o.Timeout != 3*time.Second {
		t.Errorf("options: %+v", o)
	}

	if _, err := NewClientConfig(ClientFileOption(f), ClientProfileOpts("nope")); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("missing profile: %v", err)
	}
	if _, err := NewClientConfig(ClientFileOption("")); err == nil {
		t.Error("empty path accepted")
	}
	if _, err := NewClientConfig(ClientFileOption(write(t, "bad.hcl", "client {"))); err == nil {
		t.Error("bad file accepted")
	}

	cfg := &ClientConfig{Clients: []*Client{{Name: "x"}}}
	if c, err := NewClientConfig(ClientConfigOpts(cfg), ClientProfileOpts("x")); err != nil || c.Url == "" {
		t.Errorf("config opts: %+v %v", c, err)
	}
}

// Flags override the profile only when given.
func TestClientCliOpts(t *testing.T) {
	f := write(t, "client.hcl", `
client "default" {
  host     = "10.0.0.5"
  username = "file"
}
client "other" {
  port = 5000
}
`)
	run := func(args ...string) (*Client, error) {
		var got *Client
		var err error
		cmd := &cli.Command{
			Name: "hxe",
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "config"},
				&cli.StringFlag{Name: "profile", Value: "default"},
				&cli.StringFlag{Name: "url"},
				&cli.StringFlag{Name: "username"},
				&cli.StringFlag{Name: "password"},
				&cli.DurationFlag{Name: "timeout"},
			},
			Action: func(ctx context.Context, cmd *cli.Command) error {
				got, err = NewClientConfig(ClientProfileOpts(cmd.String("profile")), ClientCliOpts(ctx, cmd))
				return nil
			},
		}
		if rerr := cmd.Run(context.Background(), append([]string{"hxe"}, args...)); rerr != nil {
			return nil, rerr
		}
		return got, err
	}

	c, err := run("--config", f)
	if err != nil {
		t.Fatal(err)
	}
	if c.Url != "nats://10.0.0.5:3143" || c.Username != "file" {
		t.Errorf("no overrides: %+v", c)
	}

	c, err = run("--config", f, "--url", "nats://h:1", "--username", "flag", "--password", "pw", "--timeout", "2s")
	if err != nil {
		t.Fatal(err)
	}
	if c.Url != "nats://h:1" || c.Username != "flag" || c.Password != "pw" || c.Timeout != 2*time.Second {
		t.Errorf("overrides: %+v", c)
	}

	c, err = run("--config", f, "--profile", "other")
	if err != nil || c.Url != "nats://127.0.0.1:5000" {
		t.Errorf("profile flag: %+v %v", c, err)
	}

	if _, err := run("--config", filepath.Join(t.TempDir(), "missing.hcl")); err == nil {
		t.Error("missing file accepted")
	}
}

// Default options write the embedded config to the user config dir once.
func TestDefaultOptions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("HOME", home)

	c, err := NewClientConfig(ClientDefaultOptions(), ClientProfileOpts("default"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Url != "nats://127.0.0.1:3143" {
		t.Errorf("default client: %+v", c)
	}

	a, err := NewAgentConfig(AgentDefaultOpts())
	if err != nil {
		t.Fatal(err)
	}
	dir, _ := UserDir()
	if a.Dir() != dir || a.DatabaseFile() != filepath.Join(dir, "agent.db") {
		t.Errorf("agent dirs: %s %s", a.Dir(), a.DatabaseFile())
	}
	for _, f := range []string{CLIENT_CONFIG_FILE, AGENT_CONFIG_FILE} {
		fi, err := os.Stat(filepath.Join(dir, f))
		if err != nil {
			t.Error(err)
		} else if fi.Mode().Perm() != 0o600 {
			t.Errorf("%s: mode %v, want 0600", f, fi.Mode().Perm())
		}
	}

	// An edited file is not overwritten.
	edited := filepath.Join(dir, AGENT_CONFIG_FILE)
	if err := os.WriteFile(edited, []byte("debug = true\nserver \"hxe\" {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err = NewAgentConfig(AgentDefaultOpts())
	if err != nil || !a.Debug {
		t.Errorf("edited config: %+v %v", a, err)
	}
}

func TestAgentFileErrors(t *testing.T) {
	if _, err := NewAgentConfig(AgentFileOpts("")); err == nil {
		t.Error("empty path accepted")
	}
	if _, err := NewAgentConfig(AgentFileOpts(write(t, "agent.hcl", "server {"))); err == nil {
		t.Error("bad file accepted")
	}
}

func TestHCLFunctions(t *testing.T) {
	f := write(t, "fn.hcl", `
s = seconds(2)
m = minutes(3)
h = hours(4)
d = days(5)
t = date("2024/02/29")
`)
	var v struct {
		S int64 `hcl:"s"`
		M int64 `hcl:"m"`
		H int64 `hcl:"h"`
		D int64 `hcl:"d"`
		T int64 `hcl:"t"`
	}
	if err := decodeTest(f, &v); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2024, 2, 29, 0, 0, 0, 0, time.UTC).Unix()
	if time.Duration(v.S) != 2*time.Second || time.Duration(v.M) != 3*time.Minute ||
		time.Duration(v.H) != 4*time.Hour || time.Duration(v.D) != 5*24*time.Hour || v.T != want {
		t.Errorf("got %+v, date want %d", v, want)
	}

	for _, bad := range []string{`x = date("2024-02-29")`, `x = seconds("a")`, `x = minutes("a")`, `x = hours("a")`, `x = days("a")`} {
		var w struct {
			X int64 `hcl:"x"`
		}
		if err := decodeTest(write(t, "bad.hcl", bad), &w); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func decodeTest(file string, v any) error {
	return hclsimple.DecodeFile(file, CtxFunctions, v)
}

func TestAgentDataDir(t *testing.T) {
	dir := t.TempDir()
	for data, want := range map[string]string{
		"":             dir,
		"state":        filepath.Join(dir, "state"),
		"/var/lib/hxe": "/var/lib/hxe",
	} {
		file := filepath.Join(dir, "agent.hcl")
		body := "server \"hxe\" {}\n"
		if data != "" {
			body = fmt.Sprintf("data = %q\n", data) + body
		}
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		c, err := NewAgentConfig(AgentFileOpts(file))
		if err != nil {
			t.Fatal(err)
		}
		if c.Dir() != want || c.DatabaseFile() != filepath.Join(want, AGENT_DB_FILE) {
			t.Errorf("data %q: dir %q, db %q", data, c.Dir(), c.DatabaseFile())
		}
	}
}

func TestNodeName(t *testing.T) {
	if got := (&Server{Node: "web-1"}).NodeName(); got != "web-1" {
		t.Errorf("NodeName = %q", got)
	}
	got := (&Server{}).NodeName()
	for _, r := range got {
		if r == '.' || r == ' ' || r == '*' || r == '>' {
			t.Errorf("host-derived node name %q has %q", got, r)
		}
	}
	if got == "" {
		t.Error("empty node name")
	}
}
