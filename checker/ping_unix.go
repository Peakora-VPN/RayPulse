//go:build !windows

package checker

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"net"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

func echoICMP(address net.IPAddr, timeout time.Duration) (time.Duration, error) {
	deadline := time.Now().Add(timeout)
	var request, reply icmp.Type = ipv4.ICMPTypeEcho, ipv4.ICMPTypeEchoReply
	network, rawNetwork, local, protocol := "udp4", "ip4:icmp", "0.0.0.0", 1
	if address.IP.To4() == nil {
		request, reply = ipv6.ICMPTypeEchoRequest, ipv6.ICMPTypeEchoReply
		network, rawNetwork, local, protocol = "udp6", "ip6:ipv6-icmp", "::", 58
	}
	var peer net.Addr = &net.UDPAddr{IP: address.IP, Zone: address.Zone}
	socket, err := icmp.ListenPacket(network, local)
	if err != nil {
		socket, err = icmp.ListenPacket(rawNetwork, local)
		if err != nil {
			return 0, fmt.Errorf("open ICMP socket: %w", err)
		}
		peer = &address
	}
	defer socket.Close()
	if err := socket.SetDeadline(deadline); err != nil {
		return 0, err
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	packet, err := (&icmp.Message{
		Type: request,
		Body: &icmp.Echo{ID: int(nonce[0])<<8 | int(nonce[1]), Seq: 1, Data: nonce[:]},
	}).Marshal(nil)
	if err != nil {
		return 0, err
	}
	start := time.Now()
	if _, err := socket.WriteTo(packet, peer); err != nil {
		return 0, err
	}
	var buffer [512]byte
	for {
		size, _, err := socket.ReadFrom(buffer[:])
		if err != nil {
			return 0, err
		}
		latency := time.Since(start)
		message, err := icmp.ParseMessage(protocol, buffer[:size])
		if err == nil && message.Type == reply {
			if echo, ok := message.Body.(*icmp.Echo); ok && bytes.Equal(echo.Data, nonce[:]) {
				return latency, nil
			}
		}
	}
}
