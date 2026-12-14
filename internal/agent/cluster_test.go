package agent

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/rangertaha/hxe/internal/config"

	pclient "github.com/rangertaha/hxe/internal/services/program/client"
	"github.com/rangertaha/hxe/internal/services/program/models"
)

// freePorts returns n TCP ports that were free a moment ago.
func freePorts(t *testing.T, n int) []int {
	t.Helper()
	var ports []int
	for range n {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		ports = append(ports, ln.Addr().(*net.TCPAddr).Port)
	}
	return ports
}

func clusterConfig(node string, clientPort, port int, routes []int) string {
	var urls []string
	for _, p := range routes {
		urls = append(urls, fmt.Sprintf("%q", fmt.Sprintf("nats://127.0.0.1:%d", p)))
	}
	return fmt.Sprintf(`
banner = false
server "hxe" {
  node    = %q
  host    = "127.0.0.1"
  port    = %d
  metrics = "off"
  cluster {
    host     = "127.0.0.1"
    port     = %d
    routes   = [%s]
    username = "route"
    password = "secret"
  }
}
service "programs" {
  metrics_interval = "100ms"
  stop_on_exit     = true
}
`, node, clientPort, port, strings.Join(urls, ", "))
}

func nodeNames(nodes []pclient.Node) string {
	var names []string
	for _, n := range nodes {
		names = append(names, n.Name)
	}
	return strings.Join(names, ",")
}

// Three servers joined by NATS routes, managed through a connection to one.
func TestCluster(t *testing.T) {
	names := []string{"n1", "n2", "n3"}
	// Client and route ports, picked together so none of them collide.
	all := freePorts(t, 2*len(names))
	ports, clientPorts := all[:len(names)], all[len(names):]
	clients := map[string]*pclient.Client{}
	stops := map[string]func(){}
	agents := map[string]*Agent{}
	for i, name := range names {
		var routes []int
		for j, p := range ports {
			if j != i {
				routes = append(routes, p)
			}
		}
		a, c, stop := startAgentWith(t, t.TempDir(), clusterConfig(name, clientPorts[i], ports[i], routes))
		clients[name], stops[name], agents[name] = c, stop, a
	}
	c := clients["n1"]
	must := mustFor(t)

	if got := c.Node(); got != "n1" {
		t.Fatalf("Node() = %q, want n1", got)
	}
	waitFor(t, "3 nodes", func() bool {
		nodes, err := c.Nodes()
		return err == nil && nodeNames(nodes) == "n1,n2,n3"
	})

	// Live streams from every node, through n1.
	var (
		mu      sync.Mutex
		events  = map[string]bool{}
		metrics = map[string]bool{}
	)
	evSub, err := c.On("*").Events("*", func(ev models.Event) {
		mu.Lock()
		events[ev.Node+":"+ev.Program+":"+ev.State] = true
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = evSub.Unsubscribe() }()
	mSub, err := c.On("*").Watch("*", func(p *models.Program) {
		mu.Lock()
		metrics[p.Node+":"+p.Name] = true
		mu.Unlock()
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = mSub.Unsubscribe() }()

	// The same name on every node, each with its own definition.
	for _, name := range names {
		must(c.On(name).Create(&models.Program{
			Name:    "echo",
			Exec:    `while read -r l; do echo "` + name + ` got $l"; done`,
			Enabled: true,
		}))
	}

	progs, err := c.ListAll()
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, p := range progs {
		listed = append(listed, p.Node+":"+p.Name)
	}
	if got := strings.Join(listed, ","); got != "n1:echo,n2:echo,n3:echo" {
		t.Fatalf("ListAll = %s", got)
	}

	// node:name references reach the other servers.
	for _, name := range names {
		target, ref, err := c.Target(name + ":echo")
		if err != nil {
			t.Fatal(err)
		}
		resp := must(target.Start(ref))
		if p := resp.Programs[0]; p.Node != name || p.Status != models.StateRunning {
			t.Fatalf("start %s:echo: %+v", name, p)
		}
	}

	// Output from n3 followed through n1.
	n3, ref, _ := c.Target("n3:echo")
	got := make(chan string, 8)
	resp := must(n3.Get(ref))
	sub, err := n3.Follow(models.IDString(resp.Programs[0].ID), func(l models.Line) { got <- l.Text })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sub.Unsubscribe() }()
	must(n3.Input(ref, "hi\n"))
	if line := <-got; line != "n3 got hi" {
		t.Fatalf("followed %q", line)
	}

	waitFor(t, "events and metrics from every node", func() bool {
		mu.Lock()
		defer mu.Unlock()
		for _, name := range names {
			if !events[name+":echo:running"] || !metrics[name+":echo"] {
				return false
			}
		}
		return true
	})

	// A client of n2 that fails over to another server keeps n2 as its node.
	nc2, err := nats.Connect(agents["n2"].URL(), nats.MaxReconnects(-1), nats.ReconnectWait(50*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	defer nc2.Close()
	waitFor(t, "n2 client knows the cluster", func() bool { return len(nc2.DiscoveredServers()) > 0 })
	viaN2 := pclient.New(nc2, 2*time.Second)

	// A request to a node that's down fails, and the others still list.
	stops["n2"]()
	waitFor(t, "n2 client reconnected elsewhere", func() bool {
		return nc2.IsConnected() && nc2.ConnectedServerName() != "n2"
	})
	if node := viaN2.Node(); node != "n2" {
		t.Errorf("after failover Node() = %q, want n2", node)
	}
	if _, err := viaN2.List(); err == nil {
		t.Error("List through a failed-over client reached another node")
	}
	if _, err := c.On("n2").List(); err == nil || !strings.Contains(err.Error(), `node "n2"`) {
		t.Errorf("List on a stopped node: %v", err)
	}
	waitFor(t, "n2 gone", func() bool {
		nodes, err := c.Nodes()
		return err == nil && nodeNames(nodes) == "n1,n3"
	})
	progs, err = c.ListAll()
	if err != nil || len(progs) != 2 {
		t.Fatalf("ListAll without n2 = %d programs, %v", len(progs), err)
	}

	// The cluster is the same from another member.
	nodes, err := clients["n3"].Nodes()
	if err != nil || nodeNames(nodes) != "n1,n3" {
		t.Errorf("nodes from n3 = %v, %v", nodeNames(nodes), err)
	}

	if _, _, err := c.Target("bad.node:echo"); err == nil {
		t.Error("Target accepted an invalid node name")
	}
}

func TestClusterOptsDefaults(t *testing.T) {
	opts := &server.Options{Host: "127.0.0.1"}
	err := clusterOpts(opts, &config.Cluster{Routes: []string{"nats://10.0.0.2:6222"}, Username: "u", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	c := opts.Cluster
	if c.Name != "hxe" || c.Host != "0.0.0.0" || c.Port != config.DefaultClusterPort {
		t.Errorf("cluster opts = %+v", c)
	}
	if len(opts.Routes) != 1 || opts.Routes[0].User.String() != "u:p" {
		t.Errorf("routes = %v", opts.Routes)
	}
	if err := clusterOpts(opts, &config.Cluster{Routes: []string{"10.0.0.2"}}); err == nil {
		t.Error("route without a scheme was accepted")
	}
}
