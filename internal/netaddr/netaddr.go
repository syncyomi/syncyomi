package netaddr

import (
	"cmp"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
)

const maxAddresses = 3

var virtualInterfacePrefixes = []string{
	"docker", "br-", "veth", "virbr", "cni", "flannel", "podman", "lxc", "vmnet", "vboxnet",
}

var networkRanges = []netip.Prefix{
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("100.64.0.0/10"),
}

var containerMarkerFiles = []string{"/.dockerenv", "/run/.containerenv"}

type Interface struct {
	Name  string
	Flags net.Flags
	Addrs []netip.Addr
}

type candidate struct {
	address string
	rank    int
}

func Reachable(interfaces []Interface, inContainer bool) []string {
	if inContainer {
		return []string{}
	}

	var candidates []candidate
	for _, iface := range interfaces {
		if !isPhysical(iface) {
			continue
		}
		for _, addr := range iface.Addrs {
			if rank := rangeRank(addr); rank >= 0 {
				candidates = append(candidates, candidate{address: addr.String(), rank: rank})
			}
		}
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int { return cmp.Compare(a.rank, b.rank) })

	top := candidates[:min(len(candidates), maxAddresses)]
	addresses := make([]string, 0, len(top))
	for _, c := range top {
		addresses = append(addresses, c.address)
	}
	return addresses
}

func isPhysical(iface Interface) bool {
	if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
		return false
	}
	return !slices.ContainsFunc(virtualInterfacePrefixes, func(prefix string) bool {
		return strings.HasPrefix(iface.Name, prefix)
	})
}

func rangeRank(addr netip.Addr) int {
	if !addr.Is4() {
		return -1
	}
	return slices.IndexFunc(networkRanges, func(prefix netip.Prefix) bool { return prefix.Contains(addr) })
}

func InContainer(exists func(path string) bool, getenv func(key string) string) bool {
	return slices.ContainsFunc(containerMarkerFiles, exists) || getenv("KUBERNETES_SERVICE_HOST") != ""
}

func Lookup() ([]string, error) {
	if InContainer(fileExists, os.Getenv) {
		return []string{}, nil
	}

	systemInterfaces, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("list network interfaces: %w", err)
	}

	interfaces := make([]Interface, 0, len(systemInterfaces))
	for _, systemInterface := range systemInterfaces {
		addrs, err := systemInterface.Addrs()
		if err != nil {
			return nil, fmt.Errorf("list addresses of %s: %w", systemInterface.Name, err)
		}
		interfaces = append(interfaces, Interface{
			Name:  systemInterface.Name,
			Flags: systemInterface.Flags,
			Addrs: ipsOf(addrs),
		})
	}
	return Reachable(interfaces, false), nil
}

func ipsOf(addrs []net.Addr) []netip.Addr {
	ips := make([]netip.Addr, 0, len(addrs))
	for _, addr := range addrs {
		var ip net.IP
		switch a := addr.(type) {
		case *net.IPNet:
			ip = a.IP
		case *net.IPAddr:
			ip = a.IP
		default:
			continue
		}
		if parsed, ok := netip.AddrFromSlice(ip); ok {
			ips = append(ips, parsed.Unmap())
		}
	}
	return ips
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
