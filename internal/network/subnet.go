package network

import "net/netip"

const RealIPHeader = "X-Real-IP"

func AllowsIP(subnet netip.Prefix, values []string) bool {
	if !subnet.IsValid() {
		return true
	}
	if len(values) != 1 {
		return false
	}
	address, err := netip.ParseAddr(values[0])
	return err == nil && subnet.Contains(address)
}
