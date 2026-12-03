package subscription

import (
	"bytes"
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Peakora-VPN/RayPulse/models"
	"github.com/Peakora-VPN/RayPulse/xray"
	"github.com/xtls/xray-core/core"
	"github.com/xtls/xray-core/infra/conf/serial"
)

const vlessTestID = "12345678-abcd-abcd-abcd-123456789abc"

func buildVLESSSubscription(t *testing.T, source string) []byte {
	t.Helper()
	result, err := NewParser().Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	xray.PrepareProxyConfigs(result.Configs)
	data, err := xray.NewConfigGenerator().GenerateConfig(result.Configs, 10000, "none")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := serial.DecodeJSONConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.Build(); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestVLESSNativeOutboundKeepsXHTTPAndSocketOptions(t *testing.T) {
	const profile = `{"outbounds":[{
		"tag":"xhttp","protocol":"vless","targetStrategy":"UseIPv4",
		"settings":{"address":"example.com","port":443,"id":"` + vlessTestID + `","encryption":"none","testseed":[1,2]},
		"mux":{"enabled":false,"concurrency":4},
		"streamSettings":{"method":"xhttp","security":"tls",
			"tlsSettings":{"alpn":"h2","minVersion":"1.3","echConfigList":"example.com",
				"pinnedPeerCertSha256":"0101010101010101010101010101010101010101010101010101010101010101",
				"verifyPeerCertByName":"example.com"},
			"sockopt":{"tcpKeepAliveIdle":20},
			"finalmask":{"quicParams":{"congestion":"bbr"}},
			"xhttpSettings":{"path":"/up","mode":"stream-up","extra":{
				"headers":{"X-Test":"fixture"},
				"xPaddingBytes":"100-200",
				"xmux":{"maxConcurrency":"2-4"},
				"downloadSettings":{"address":"download.example.com","port":8443,"network":"xhttp","security":"tls",
					"xhttpSettings":{"path":"/down","headers":{"X-Down":"fixture"}}}
			}}
		}
	}]}`
	data := buildVLESSSubscription(t, profile)
	for _, field := range []string{"targetStrategy", "testseed", "mux", "sockopt", "minVersion", "echConfigList",
		"pinnedPeerCertSha256", "verifyPeerCertByName", "finalmask", "downloadSettings", "X-Down", "xmux", "xPaddingBytes"} {
		if !bytes.Contains(data, []byte(`"`+field+`"`)) {
			t.Errorf("generated VLESS outbound omits %q", field)
		}
	}
}

func TestVLESSXHTTPSharePreservesNestedOptions(t *testing.T) {
	for _, mode := range []string{"auto", "packet-up", "stream-up", "stream-one"} {
		t.Run(mode, func(t *testing.T) {
			extra := map[string]any{"xPaddingBytes": "100-200", "xmux": map[string]any{"maxConcurrency": "2-4"}}
			if mode != "stream-one" {
				extra["downloadSettings"] = map[string]any{
					"address": "download.example.com", "port": 8443, "security": "tls",
					"network": "xhttp", "xhttpSettings": map[string]any{"path": "/down"},
				}
			}
			extraJSON, err := json.Marshal(extra)
			if err != nil {
				t.Fatal(err)
			}
			query := url.Values{
				"type": {"xhttp"}, "security": {"reality"}, "sni": {"example.com"}, "fp": {"chrome"},
				"pbk": {"jnsDTya4elAlV-czGFJbvOHJFdXWn7MGGwmKzZ_hoTQ"}, "spx": {"/probe"},
				"path": {"/upload"}, "mode": {mode}, "extra": {string(extraJSON)},
				"fm": {`{"quicParams":{"congestion":"bbr"}}`},
			}
			data := buildVLESSSubscription(t, "vless://"+vlessTestID+"@example.com:443?"+query.Encode())
			for _, value := range []string{`"xPaddingBytes": "100-200"`, `"mode": "` + mode + `"`, `"spiderX": "/probe"`} {
				if !bytes.Contains(data, []byte(value)) {
					t.Errorf("generated outbound omits %s", value)
				}
			}
			if mode != "stream-one" && !bytes.Contains(data, []byte(`"downloadSettings"`)) {
				t.Error("generated outbound omits downloadSettings")
			}
		})
	}
}

func TestRemoteVLESSRejectsLocalOptions(t *testing.T) {
	unsafeJSON := fmt.Sprintf(`{"outbounds":[{"protocol":"vless","settings":{"address":"example.com","port":443,"id":"%s","encryption":"none"},"streamSettings":{"security":"tls","tlsSettings":{"masterKeyLog":"fixture.log"}}}]}`, vlessTestID)
	unsafeXDrive := fmt.Sprintf(`{"outbounds":[{"protocol":"vless","settings":{"address":"example.com","port":443,"id":"%s","encryption":"none"},"streamSettings":{"network":"xdrive","xdriveSettings":{"service":"local","remoteFolder":"fixture"}}}]}`, vlessTestID)
	extra := `{"downloadSettings":{"address":"example.com","port":443,"network":"xhttp","security":"tls","tlsSettings":{"masterKeyLog":"fixture.log"}}}`
	unsafeLink := "vless://" + vlessTestID + "@example.com:443?type=xhttp&security=tls&extra=" + url.QueryEscape(extra)
	encoded := base64.StdEncoding.EncodeToString([]byte(unsafeJSON))
	for _, body := range []string{unsafeJSON, unsafeXDrive, unsafeLink, encoded, base64.StdEncoding.EncodeToString([]byte(encoded))} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprintln(w, body)
		}))
		_, err := NewParser().Parse(server.URL)
		server.Close()
		if err == nil {
			t.Errorf("accepted a remote VLESS profile with a local option (%s)", strings.SplitN(body, ":", 2)[0])
		}
	}
}

func TestVLESSNativeTransports(t *testing.T) {
	const key = "jnsDTya4elAlV-czGFJbvOHJFdXWn7MGGwmKzZ_hoTQ"
	const reality = `,"security":"reality","realitySettings":{"serverName":"example.com","fingerprint":"chrome","password":"` + key + `","spiderX":"/probe"}`
	const tls = `,"security":"tls","tlsSettings":{"serverName":"example.com","alpn":["h2"]}`
	const encrypted = "mlkem768x25519plus.native.1rtt." + key
	cases := []struct {
		name, stream, encryption, settings, outbound string
	}{
		{name: "RAW TLS Vision", stream: `"network":"raw"` + tls, settings: `,"flow":"xtls-rprx-vision"`},
		{name: "TCP REALITY Vision UDP443", stream: `"network":"tcp"` + reality, settings: `,"flow":"xtls-rprx-vision-udp443"`},
		{name: "XHTTP H3", stream: `"network":"xhttp","security":"tls","tlsSettings":{"alpn":["h3"]},"xhttpSettings":{"mode":"packet-up"}`},
		{name: "SplitHTTP alias", stream: `"network":"splithttp","splithttpSettings":{"mode":"stream-one"}` + tls},
		{name: "mKCP", stream: `"network":"mkcp","kcpSettings":{"mtu":1350,"tti":30}`, encryption: encrypted},
		{name: "gRPC REALITY", stream: `"network":"grpc","grpcSettings":{"serviceName":"fixture","authority":"example.com","multiMode":true}` + reality},
		{name: "WebSocket", stream: `"network":"websocket","wsSettings":{"path":"/ws?ed=256","headers":{"X-Test":"fixture"}}` + tls},
		{name: "HTTPUpgrade", stream: `"network":"httpupgrade","httpupgradeSettings":{"path":"/up","headers":{"X-Test":"fixture"}}` + tls},
		{name: "Hysteria", stream: `"network":"hysteria","hysteriaSettings":{"version":2,"auth":"fixture","udpIdleTimeout":20},"security":"tls","tlsSettings":{"alpn":["h3"]}`},
		{name: "XDrive", stream: `"network":"xdrive","xdriveSettings":{"service":"local","remoteFolder":"fixture"}`, encryption: encrypted, outbound: `,"mux":{"enabled":true,"concurrency":4,"xudpConcurrency":4}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encryption := tc.encryption
			if encryption == "" {
				encryption = "none"
			}
			profile := fmt.Sprintf(`{"outbounds":[{"protocol":"vless","settings":{"address":"example.com","port":443,"id":"%s","encryption":"%s"%s},"streamSettings":{%s}%s}]}`,
				vlessTestID, encryption, tc.settings, tc.stream, tc.outbound)
			buildVLESSSubscription(t, profile)
		})
	}
}

func TestVLESSRejectsUnsupportedTransportCombinations(t *testing.T) {
	tests := map[string]string{
		"h2":     `"network":"h2","security":"tls"`,
		"h3":     `"network":"h3","security":"tls"`,
		"http":   `"network":"http","security":"tls"`,
		"quic":   `"network":"quic","security":"tls"`,
		"masque": `"network":"masque","security":"tls"`,
		"xtls":   `"network":"raw","security":"xtls"`,
	}
	for name, stream := range tests {
		t.Run(name, func(t *testing.T) {
			profile := fmt.Sprintf(`{"outbounds":[{"protocol":"vless","settings":{"address":"example.com","port":443,"id":"%s","encryption":"none"},"streamSettings":{%s}}]}`, vlessTestID, stream)
			result, err := NewParser().Parse(profile)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := xray.NewConfigGenerator().GenerateValidatedConfig(result.Configs, 10000, filepath.Join(t.TempDir(), "config.json"), "none"); err == nil {
				t.Fatal("expected current Xray-core to reject this combination")
			}
		})
	}
}

func TestVLESSShareEncryptionVariants(t *testing.T) {
	for _, mode := range []string{"native", "xorpub", "random"} {
		for _, roundTrip := range []string{"1rtt", "0rtt"} {
			name := mode + "." + roundTrip
			t.Run(name, func(t *testing.T) {
				secret := "mlkem768x25519plus." + name + ".jnsDTya4elAlV-czGFJbvOHJFdXWn7MGGwmKzZ_hoTQ"
				link := "vless://" + vlessTestID + "@example.com:443?type=tcp&encryption=" + secret
				data := buildVLESSSubscription(t, link)
				if !bytes.Contains(data, []byte(secret)) {
					t.Fatal("VLESS encryption parameters were lost")
				}
			})
		}
	}
}

func TestVLESSNativeChangesTriggerRefresh(t *testing.T) {
	const profile = `{"outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"example.com","port":443,"users":[{"id":"` + vlessTestID + `"}]}]},"streamSettings":{"security":"tls","sockopt":{"tcpKeepAliveIdle":20}}}]}`
	before, err := NewParser().Parse(profile)
	if err != nil {
		t.Fatal(err)
	}
	after, err := NewParser().Parse(strings.Replace(profile, "20", "30", 1))
	if err != nil {
		t.Fatal(err)
	}
	if xray.IsConfigsEqual(before.Configs, after.Configs) {
		t.Fatal("a sockopt-only edit must reload the running subscription")
	}
	if before.Configs[0].StableID != after.Configs[0].StableID {
		t.Fatal("a sockopt-only edit changed the public ID")
	}
	resolved := *before.Configs[0]
	resolved.Server = "192.0.2.10"
	outbound, err := xray.NewConfigGenerator().GenerateConfig([]*models.ProxyConfig{&resolved}, 10000, "none")
	if err != nil || !bytes.Contains(outbound, []byte(`"address": "192.0.2.10"`)) || !bytes.Contains(outbound, []byte(`"encryption": "none"`)) {
		t.Fatalf("the resolved address and legacy encryption default must reach Xray: %v", err)
	}
	if !bytes.Contains(buildVLESSSubscription(t, base64.StdEncoding.EncodeToString([]byte(profile))), []byte(`"tcpKeepAliveIdle": 20`)) {
		t.Fatal("base64 Xray JSON lost native settings")
	}
}

func loopbackPort(t *testing.T, network string) int {
	t.Helper()
	if network == "udp" {
		conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		return conn.LocalAddr().(*net.UDPAddr).Port
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

func TestVLESSXHTTPLoopback(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.Header.Get("X-RayPulse-Test"))
	}))
	defer backend.Close()
	backendPort := backend.Listener.Addr().(*net.TCPAddr).Port

	fixture := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	cert := fixture.TLS.Certificates[0]
	fixture.Close()
	keyDER, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}))
	keyPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	serverKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	kemKey, err := mlkem.GenerateKey768()
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, alpn, mode string
		split, encrypted bool
	}{
		{name: "H2 auto", alpn: "h2", mode: "auto"},
		{name: "H2 packet-up", alpn: "h2", mode: "packet-up"},
		{name: "H2 stream-up separate download", alpn: "h2", mode: "stream-up", split: true},
		{name: "H2 stream-one", alpn: "h2", mode: "stream-one"},
		{name: "H3 packet-up with VLESS Encryption", alpn: "h3", mode: "packet-up", encrypted: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			network := "tcp"
			if tc.alpn == "h3" {
				network = "udp"
			}
			serverPort := loopbackPort(t, network)
			encryption, decryption := "none", "none"
			if tc.encrypted {
				encryption = "mlkem768x25519plus.native.1rtt." + base64.RawURLEncoding.EncodeToString(serverKey.PublicKey().Bytes()) +
					"." + base64.RawURLEncoding.EncodeToString(kemKey.EncapsulationKey().Bytes())
				decryption = "mlkem768x25519plus.native.600s." + base64.RawURLEncoding.EncodeToString(serverKey.Bytes()) +
					"." + base64.RawURLEncoding.EncodeToString(kemKey.Bytes())
			}
			serverJSON := fmt.Sprintf(`{"log":{"loglevel":"none"},"inbounds":[{"listen":"127.0.0.1","port":%d,"protocol":"vless",
				"settings":{"clients":[{"id":"%s"}],"decryption":"%s"},
				"streamSettings":{"network":"xhttp","security":"tls",
					"tlsSettings":{"alpn":[%q],"certificates":[{"certificate":[%q],"key":[%q]}]},
					"xhttpSettings":{"path":"/transport","mode":"auto"}}}],
				"outbounds":[{"protocol":"freedom","settings":{"finalRules":[{"action":"allow","ip":["127.0.0.1"],"port":%d}]}}]}`,
				serverPort, vlessTestID, decryption, tc.alpn, certPEM, keyPEM, backendPort)
			server, err := core.StartInstance("json", []byte(serverJSON))
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()

			down := ""
			if tc.split {
				down = fmt.Sprintf(`,"downloadSettings":{"address":"127.0.0.1","port":%d,"network":"xhttp","security":"tls",
					"tlsSettings":{"alpn":["h2"],"certificates":[{"usage":"verify","certificate":[%q]}]},
					"xhttpSettings":{"path":"/transport","headers":{"X-Download":"fixture"}}}`, serverPort, certPEM)
			}
			source := fmt.Sprintf(`{"outbounds":[{"protocol":"vless","settings":{"id":"%s","address":"127.0.0.1","port":%d,"encryption":"%s"},
				"streamSettings":{"network":"xhttp","security":"tls","tlsSettings":{"alpn":[%q],"certificates":[{"usage":"verify","certificate":[%q]}]},
				"xhttpSettings":{"path":"/transport","mode":%q,"extra":{"xPaddingBytes":"100-200","headers":{"X-Upload":"fixture"}%s}}}}]}`,
				vlessTestID, serverPort, encryption, tc.alpn, certPEM, tc.mode, down)
			parsed, err := NewParser().Parse(source)
			if err != nil {
				t.Fatal(err)
			}
			port := loopbackPort(t, "tcp")
			configPath := filepath.Join(t.TempDir(), "client.json")
			xray.PrepareProxyConfigs(parsed.Configs)
			if _, err := xray.NewConfigGenerator().GenerateValidatedConfig(parsed.Configs, port, configPath, "none"); err != nil {
				t.Fatal(err)
			}
			runner := xray.NewRunner(configPath)
			if err := runner.Start(); err != nil {
				t.Fatal(err)
			}
			defer runner.Stop()

			transport := &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "socks5", Host: fmt.Sprintf("127.0.0.1:%d", port)})}
			defer transport.CloseIdleConnections()
			client := &http.Client{Transport: transport, Timeout: 8 * time.Second}
			req, err := http.NewRequest(http.MethodGet, backend.URL, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("X-RayPulse-Test", "raypulse fixture")
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			if err != nil || resp.StatusCode != 200 || string(body) != "raypulse fixture" {
				t.Fatalf("invalid response through VLESS XHTTP: status=%d, body=%q, err=%v", resp.StatusCode, body, err)
			}
		})
	}
}
