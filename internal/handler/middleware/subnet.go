package middleware

import (
	"net/http"
	"net/netip"
	"strings"

	"github.com/MeleshinDA-1/metrics-collector/internal/network"
)

func RestrictMetricUpdates(next http.Handler, subnet netip.Prefix) http.Handler {
	if !subnet.IsValid() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if r.Method == http.MethodPost &&
			(path == "/updates/" || path == "/update" || strings.HasPrefix(path, "/update/")) &&
			!network.AllowsIP(subnet, r.Header.Values(network.RealIPHeader)) {
			http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
