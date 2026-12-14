package agent

import (
	"context"
	"net"
)

func localIP(ctx context.Context, serverAddress string) (string, error) {
	dialer := net.Dialer{Timeout: requestTimeout}
	connection, err := dialer.DialContext(ctx, "udp", serverAddress)
	if err != nil {
		return "", err
	}
	defer connection.Close()

	return connection.LocalAddr().(*net.UDPAddr).IP.String(), nil
}
