package netaddr

import (
	"net"
	"net/netip"
	"slices"
	"testing"
)

const up = net.FlagUp | net.FlagBroadcast | net.FlagMulticast

func iface(name string, flags net.Flags, addrs ...string) Interface {
	parsed := make([]netip.Addr, 0, len(addrs))
	for _, addr := range addrs {
		parsed = append(parsed, netip.MustParseAddr(addr))
	}
	return Interface{Name: name, Flags: flags, Addrs: parsed}
}

func TestReachable(t *testing.T) {
	tests := []struct {
		name        string
		interfaces  []Interface
		inContainer bool
		want        []string
	}{
		{
			name:       "keeps a private address on an ethernet interface",
			interfaces: []Interface{iface("eth0", up, "192.168.0.14")},
			want:       []string{"192.168.0.14"},
		},
		{
			name:       "skips the loopback interface",
			interfaces: []Interface{iface("lo", up|net.FlagLoopback, "127.0.0.1", "10.0.0.1")},
			want:       []string{},
		},
		{
			name:       "drops a loopback address on another interface",
			interfaces: []Interface{iface("eth0", up, "127.0.0.2")},
			want:       []string{},
		},
		{
			name:       "skips an interface that is down",
			interfaces: []Interface{iface("eth1", net.FlagBroadcast, "192.168.0.14")},
			want:       []string{},
		},
		{
			name: "skips container and virtual machine bridges",
			interfaces: []Interface{
				iface("docker0", up, "172.17.0.1"),
				iface("br-1a2b3c", up, "172.18.0.1"),
				iface("veth9f8e", up, "10.200.0.1"),
				iface("virbr0", up, "192.168.122.1"),
				iface("cni0", up, "10.88.0.1"),
				iface("flannel.1", up, "10.244.0.0"),
				iface("podman1", up, "10.89.0.1"),
				iface("lxcbr0", up, "10.0.3.1"),
				iface("vmnet8", up, "192.168.56.1"),
				iface("vboxnet0", up, "192.168.57.1"),
				iface("wlan0", up, "192.168.0.14"),
			},
			want: []string{"192.168.0.14"},
		},
		{
			name:       "drops public, link-local and multicast addresses",
			interfaces: []Interface{iface("eth0", up, "203.0.113.7", "8.8.8.8", "169.254.10.20", "224.0.0.251")},
			want:       []string{},
		},
		{
			name:       "ignores IPv6 addresses",
			interfaces: []Interface{iface("eth0", up, "fd00::14", "fe80::1", "2001:db8::1")},
			want:       []string{},
		},
		{
			name: "keeps the edges of each private range",
			interfaces: []Interface{
				iface("eth0", up, "172.15.255.255", "172.16.0.1", "172.31.255.254", "172.32.0.1"),
				iface("eth1", up, "100.63.255.255", "100.64.0.1", "100.127.255.254", "100.128.0.1"),
			},
			want: []string{"172.16.0.1", "172.31.255.254", "100.64.0.1"},
		},
		{
			name: "orders the home network first, then 10, then 172.16, then the carrier range",
			interfaces: []Interface{
				iface("tailscale0", up, "100.101.102.103"),
				iface("eth1", up, "172.20.0.5"),
				iface("eth0", up, "10.0.0.5"),
				iface("wlan0", up, "192.168.0.14"),
			},
			want: []string{"192.168.0.14", "10.0.0.5", "172.20.0.5"},
		},
		{
			name: "keeps the interface order within a range",
			interfaces: []Interface{
				iface("eth0", up, "10.9.0.1"),
				iface("wlan0", up, "192.168.1.30", "192.168.0.14"),
				iface("eth1", up, "10.1.0.1"),
			},
			want: []string{"192.168.1.30", "192.168.0.14", "10.9.0.1"},
		},
		{
			name: "offers at most three addresses",
			interfaces: []Interface{
				iface("eth0", up, "192.168.0.11", "192.168.0.12", "192.168.0.13", "192.168.0.14"),
			},
			want: []string{"192.168.0.11", "192.168.0.12", "192.168.0.13"},
		},
		{
			name:        "offers nothing inside a container",
			interfaces:  []Interface{iface("eth0", up, "192.168.0.14")},
			inContainer: true,
			want:        []string{},
		},
		{
			name: "offers nothing when there are no interfaces",
			want: []string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Reachable(tc.interfaces, tc.inContainer)

			if got == nil || !slices.Equal(got, tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestInContainer(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		env   map[string]string
		want  bool
	}{
		{name: "a plain host", want: false},
		{name: "docker", files: []string{"/.dockerenv"}, want: true},
		{name: "podman", files: []string{"/run/.containerenv"}, want: true},
		{name: "kubernetes", env: map[string]string{"KUBERNETES_SERVICE_HOST": "10.96.0.1"}, want: true},
		{name: "an unrelated file and variable", files: []string{"/etc/hosts"}, env: map[string]string{"HOME": "/root"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			exists := func(path string) bool { return slices.Contains(tc.files, path) }
			getenv := func(key string) string { return tc.env[key] }

			if got := InContainer(exists, getenv); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
