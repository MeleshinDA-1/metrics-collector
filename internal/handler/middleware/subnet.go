package middleware

import (
	"net/http"
	"net/netip"

	"github.com/MeleshinDA-1/metrics-collector/internal/network"
)

func RequireTrustedSubnet(next http.Handler, subnet netip.Prefix) http.Handler {
	if !subnet.IsValid() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !network.AllowsIP(subnet, r.Header.Values(network.RealIPHeader)) {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
