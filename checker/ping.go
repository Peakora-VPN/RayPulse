package checker

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/Peakora-VPN/RayPulse/models"
)

func (pc *ProxyChecker) checkDirectPing(proxy *models.ProxyConfig) (bool, string, time.Duration, error) {
	timeout := time.Duration(pc.ipCheckTimeout) * time.Second
	host := strings.TrimSuffix(strings.TrimPrefix(proxy.Server, "["), "]")
	if pc.checkMethod == "tcp" {
		address := net.JoinHostPort(host, strconv.Itoa(proxy.Port))
		start := time.Now()
		conn, err := net.DialTimeout("tcp", address, timeout)
		if err != nil {
			return false, "", 0, err
		}
		latency := time.Since(start)
		conn.Close()
		return true, "TCP: " + address, latency, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return false, "", 0, err
	}
	deadline, _ := ctx.Deadline()
	for i, address := range addresses {
		budget := time.Until(deadline) / time.Duration(len(addresses)-i)
		if budget <= 0 {
			err = context.DeadlineExceeded
			break
		}
		latency, pingErr := echoICMP(address, budget)
		if pingErr == nil {
			return true, "ICMP: " + address.String(), latency, nil
		}
		err = pingErr
	}
	return false, "", 0, fmt.Errorf("ICMP echo to %s failed: %w", host, err)
}
