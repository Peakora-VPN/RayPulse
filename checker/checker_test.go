package checker

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Peakora-VPN/RayPulse/metrics"
	"github.com/Peakora-VPN/RayPulse/models"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/xtls/xray-core/core"
	_ "github.com/xtls/xray-core/main/distro/all"
)

func TestCheckProxyRetries(t *testing.T) {
	const interval = 25 * time.Millisecond
	for _, tc := range []struct {
		name       string
		retries    int
		success    int32 // attempt that returns 204, or 0 for permanent failure
		disconnect bool
		attempts   uint64
	}{
		{name: "first success", retries: 2, success: 1, attempts: 1},
		{name: "recovers", retries: 2, success: 2, attempts: 2},
		{name: "transport error", retries: 1, success: 2, disconnect: true, attempts: 2},
		{name: "exhausted", retries: 2, attempts: 3},
		{name: "disabled", attempts: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				attempt := requests.Add(1)
				if tc.disconnect && attempt == 1 {
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					conn.Close()
					return
				}
				if attempt == tc.success {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			t.Cleanup(target.Close)

			proxy := mkProxy("example.test", "Test", "test")
			pc := NewProxyChecker([]*models.ProxyConfig{proxy}, startTestSOCKS(t, target), "", 5, target.URL, "", 5, 1, "status", 0,
				RetryPolicy{Count: tc.retries, Interval: interval}, PingOptions{})
			start := time.Now()
			pc.CheckProxy(proxy)
			result, found := pc.GetProxyResultByStableID(proxy.StableID)
			if !found || result.Attempts != tc.attempts || result.Online != (tc.success > 0) || result.LastCheck < start.Unix() {
				t.Fatalf("unexpected result: %+v, found=%v", result, found)
			}
			if got := uint64(requests.Load()); got != tc.attempts {
				t.Errorf("HTTP requests = %d, want %d", got, tc.attempts)
			}
			if elapsed := time.Since(start); elapsed < time.Duration(tc.attempts-1)*interval {
				t.Errorf("check completed before retry delays elapsed: %v", elapsed)
			}
			if !result.Online && result.Latency != 0 {
				t.Errorf("failed check latency = %v, want 0", result.Latency)
			}
			want := fmt.Sprintf(`# HELP xray_proxy_check_attempts Number of attempts in the last completed proxy check, including the first attempt
# TYPE xray_proxy_check_attempts gauge
xray_proxy_check_attempts{address="example.test:443",group_name="",name="Test",protocol="vless",stable_id="test",sub_name="sub"} %d
`, tc.attempts)
			if err := testutil.CollectAndCompare(metrics.NewCollector("", pc), strings.NewReader(want), "xray_proxy_check_attempts"); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestProxyPingConnections(t *testing.T) {
	for _, tc := range []struct {
		mode, method string
		requests     int
		close        bool
	}{
		{mode: "default", method: http.MethodGet, requests: 1},
		{mode: "double", method: http.MethodHead, requests: 2},
		{mode: "keepalive", method: http.MethodGet, requests: 2},
		{mode: "keepalive", method: http.MethodHead, requests: 4, close: true},
	} {
		t.Run(tc.mode+"/"+tc.method, func(t *testing.T) {
			clients := make(chan string, tc.requests)
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != tc.method {
					t.Errorf("request method = %s, want %s", r.Method, tc.method)
				}
				select {
				case clients <- r.RemoteAddr:
				default:
					t.Error("unexpected extra request")
				}
				if tc.close {
					w.Header().Set("Connection", "close")
				}
				fmt.Fprint(w, "ping")
			}))
			t.Cleanup(target.Close)

			method := "proxy"
			if tc.method == http.MethodHead {
				method = "proxy-head"
			}
			proxy := mkProxy("example.test", "Test", "test")
			pc := NewProxyChecker([]*models.ProxyConfig{proxy}, startTestSOCKS(t, target), "", 5, "", "", 5, 1, method, 0,
				RetryPolicy{Count: 1}, PingOptions{URL: target.URL, Mode: tc.mode})
			pc.CheckAllProxies()

			result, found := pc.GetProxyResultByStableID(proxy.StableID)
			wantAttempts := uint64(1)
			if tc.close {
				wantAttempts = 2
			}
			if !found || result.Online == tc.close || result.Attempts != wantAttempts {
				t.Fatalf("unexpected result: %+v, found=%v", result, found)
			}
			if got := len(clients); got != tc.requests {
				t.Fatalf("requests = %d, want %d", got, tc.requests)
			}
			if tc.requests > 1 {
				reused := <-clients == <-clients
				if want := tc.mode == "keepalive" && !tc.close; reused != want {
					t.Errorf("second request reused connection = %v, want %v", reused, want)
				}
			}
		})
	}
}

func startTestSOCKS(t *testing.T, target *httptest.Server) int {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	socks, err := core.StartInstance("json", []byte(fmt.Sprintf(`{
		"log":{"loglevel":"none"},
		"inbounds":[{"listen":"127.0.0.1","port":%d,"protocol":"socks"}],
		"outbounds":[{"protocol":"freedom","settings":{"finalRules":[{"action":"allow","ip":["127.0.0.1"],"port":%d}]}}]
	}`, port, target.Listener.Addr().(*net.TCPAddr).Port)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { socks.Close() })
	return port
}

func TestTCPPing(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	proxy := mkProxy("127.0.0.1", "Test", "test")
	proxy.Port = listener.Addr().(*net.TCPAddr).Port
	pc := NewProxyChecker([]*models.ProxyConfig{proxy}, 0, "", 2, "", "", 0, 0, "tcp", 0, RetryPolicy{Count: 1}, PingOptions{})

	pc.CheckAllProxies()
	if result, found := pc.GetProxyResultByStableID(proxy.StableID); !found || !result.Online || result.Attempts != 1 {
		t.Fatalf("open TCP port: got %+v, found=%v", result, found)
	}
	listener.Close()
	pc.CheckAllProxies()
	if result, found := pc.GetProxyResultByStableID(proxy.StableID); !found || result.Online || result.Attempts != 2 || result.Latency != 0 {
		t.Fatalf("closed TCP port: got %+v, found=%v", result, found)
	}
}

func TestICMPPing(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "::1"} {
		t.Run(host, func(t *testing.T) {
			if runtime.GOOS == "windows" && host == "::1" {
				if err := exec.Command("ping.exe", "-6", "-n", "1", host).Run(); err != nil {
					t.Skipf("system ping cannot reach the IPv6 loopback: %v", err)
				}
			}
			proxy := mkProxy(host, "Test", "test")
			proxy.Port = 0
			pc := NewProxyChecker([]*models.ProxyConfig{proxy}, 0, "", 2, "", "", 0, 0, "icmp", 0, RetryPolicy{}, PingOptions{})
			pc.CheckAllProxies()
			result, found := pc.GetProxyResultByStableID(proxy.StableID)
			if !found || result.Attempts != 1 {
				t.Fatalf("ICMP loopback: got %+v, found=%v", result, found)
			}
			if !result.Online {
				_, _, _, err := pc.checkDirectPing(proxy)
				if errors.Is(err, os.ErrPermission) {
					t.Skipf("runner does not permit ICMP sockets: %v", err)
				}
				t.Fatalf("ICMP loopback is offline: %+v (probe error: %v)", result, err)
			}
		})
	}
}

// peakTracker records the maximum number of concurrent calls seen.
type peakTracker struct {
	cur, peak int32
	mu        sync.Mutex
}

func (p *peakTracker) enter() {
	n := atomic.AddInt32(&p.cur, 1)
	p.mu.Lock()
	if n > p.peak {
		p.peak = n
	}
	p.mu.Unlock()
}
func (p *peakTracker) leave() { atomic.AddInt32(&p.cur, -1) }

func TestRunBoundedChecks_Concurrency(t *testing.T) {
	proxies := make([]*models.ProxyConfig, 30)
	for i := range proxies {
		proxies[i] = &models.ProxyConfig{Name: "p", Index: i}
	}

	// Bounded to 4: peak concurrency must never exceed 4, and all run.
	var tr peakTracker
	var count int32
	runBoundedChecks(proxies, 4, func(*models.ProxyConfig) {
		tr.enter()
		time.Sleep(5 * time.Millisecond)
		atomic.AddInt32(&count, 1)
		tr.leave()
	})
	if tr.peak > 4 {
		t.Errorf("peak concurrency %d exceeded limit 4", tr.peak)
	}
	if count != 30 {
		t.Errorf("expected all 30 checked, got %d", count)
	}

	// Unlimited (0): checks are not bounded to a small number. Assert the peak far
	// exceeds the limited case's cap of 4 rather than exact equality to 30, which
	// would be timing-sensitive on a loaded/single-CPU runner.
	var tr2 peakTracker
	runBoundedChecks(proxies, 0, func(*models.ProxyConfig) {
		tr2.enter()
		time.Sleep(10 * time.Millisecond)
		tr2.leave()
	})
	if tr2.peak < 10 {
		t.Errorf("unlimited: expected substantial parallelism (peak >= 10), got %d", tr2.peak)
	}
}

func mkProxy(server, name, stableID string) *models.ProxyConfig {
	return &models.ProxyConfig{
		Protocol: "vless",
		Server:   server,
		Port:     443,
		Name:     name,
		SubName:  "sub",
		StableID: stableID,
	}
}

// recordUp mimics what checkProxyInternal stores on a successful check.
func recordUp(pc *ProxyChecker, p *models.ProxyConfig, lat time.Duration) {
	pc.results.Store(proxyMetricKey(p), CheckResult{
		Online:    true,
		Latency:   lat,
		LastCheck: time.Now().Unix(),
		Attempts:  1,
	})
}

// statusValue gathers the collector and returns the xray_proxy_status value for a
// given stable_id.
func statusValue(t *testing.T, c prometheus.Collector, stableID string) (float64, bool) {
	t.Helper()
	reg := prometheus.NewRegistry()
	if err := reg.Register(c); err != nil {
		t.Fatalf("register collector: %v", err)
	}
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	for _, mf := range mfs {
		if mf.GetName() != "xray_proxy_status" {
			continue
		}
		for _, m := range mf.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "stable_id" && l.GetValue() == stableID {
					return m.GetGauge().GetValue(), true
				}
			}
		}
	}
	return 0, false
}

// Reproduces the #148 scenario under the pull-collector model: a subscription
// update must not blank out a surviving proxy's metric (no blink to 0), removed
// proxies drop out immediately, and newly added proxies appear once checked.
func TestUpdateProxiesNoBlinkAndReflectsCurrentSet(t *testing.T) {
	a := mkProxy("1.1.1.1", "A", "ida")
	b := mkProxy("2.2.2.2", "B", "idb")
	pc := NewProxyChecker([]*models.ProxyConfig{a, b}, 10000, "", 5, "", "", 5, 1, "ip", 0, RetryPolicy{}, PingOptions{})
	collector := metrics.NewCollector("", pc)

	// Initial check populated A and B.
	recordUp(pc, a, 100*time.Millisecond)
	recordUp(pc, b, 200*time.Millisecond)
	if got := testutil.CollectAndCount(collector, "xray_proxy_status"); got != 2 {
		t.Fatalf("expected 2 status series after initial check, got %d", got)
	}

	// Subscription update: B removed, C added (not yet checked).
	c := mkProxy("3.3.3.3", "C", "idc")
	pc.UpdateProxies([]*models.ProxyConfig{a, c})

	// Surviving A must keep status 1 across the update — never blink to 0.
	if v, ok := statusValue(t, collector, "ida"); !ok || v != 1 {
		t.Fatalf("surviving proxy A must keep status 1 across update, got v=%v ok=%v", v, ok)
	}
	// Only A is emitted now: B is gone (not in current set), C has no result yet.
	if got := testutil.CollectAndCount(collector, "xray_proxy_status"); got != 1 {
		t.Fatalf("after update expected 1 series (A), got %d", got)
	}

	// Immediate post-update check populates C.
	recordUp(pc, c, 300*time.Millisecond)
	if got := testutil.CollectAndCount(collector, "xray_proxy_status"); got != 2 {
		t.Fatalf("after post-update check expected 2 series (A,C), got %d", got)
	}

	// B's stale result lingers in the map but is never emitted; PruneStaleResults
	// removes it for memory hygiene.
	pc.PruneStaleResults()
	if _, ok := pc.results.Load(proxyMetricKey(b)); ok {
		t.Errorf("removed proxy B should be pruned from results")
	}
	for _, p := range []*models.ProxyConfig{a, c} {
		if _, ok := pc.results.Load(proxyMetricKey(p)); !ok {
			t.Errorf("proxy %s should remain in results", p.Name)
		}
	}
}

func TestGetProxyResultLastCheck(t *testing.T) {
	a := mkProxy("1.1.1.1", "A", "ida")
	pc := NewProxyChecker([]*models.ProxyConfig{a}, 10000, "", 5, "", "", 5, 1, "ip", 0, RetryPolicy{}, PingOptions{})

	// No result yet: not found, lastCheck 0.
	if result, found := pc.GetProxyResultByStableID("ida"); found || result != (CheckResult{}) {
		t.Fatalf("expected no result before check, got %+v found=%v", result, found)
	}

	before := time.Now().Unix()
	recordUp(pc, a, 150*time.Millisecond)
	result, found := pc.GetProxyResultByStableID("ida")
	if !found || !result.Online || result.Latency != 150*time.Millisecond {
		t.Fatalf("unexpected result: %+v found=%v", result, found)
	}
	if result.LastCheck < before {
		t.Fatalf("lastCheck %d should be >= %d", result.LastCheck, before)
	}
}

// Regression for #172: two proxies with the SAME name but different stable_id must
// resolve to their own result by stable_id, not to the first same-named proxy's.
func TestGetProxyResultByStableID_DuplicateNames(t *testing.T) {
	up := &models.ProxyConfig{Protocol: "socks", Server: "1.1.1.1", Port: 1080, Name: "Dup", StableID: "id-up"}
	down := &models.ProxyConfig{Protocol: "socks", Server: "2.2.2.2", Port: 1080, Name: "Dup", StableID: "id-down"}
	pc := NewProxyChecker([]*models.ProxyConfig{up, down}, 10000, "", 5, "", "", 5, 1, "status", 0, RetryPolicy{}, PingOptions{})

	// up is healthy, down failed — same name, different stable_id.
	pc.results.Store(proxyMetricKey(up), CheckResult{Online: true, Latency: 100 * time.Millisecond, LastCheck: time.Now().Unix(), Attempts: 1})
	pc.results.Store(proxyMetricKey(down), CheckResult{LastCheck: time.Now().Unix(), Attempts: 3})

	if result, found := pc.GetProxyResultByStableID("id-up"); !found || !result.Online || result.Attempts != 1 {
		t.Errorf("id-up should be online after one attempt, got %+v found=%v", result, found)
	}
	// The bug: name lookup returned the first ("up") result for "down". By stable_id
	// it must be offline.
	if result, found := pc.GetProxyResultByStableID("id-down"); !found || result.Online || result.Attempts != 3 {
		t.Errorf("id-down should be offline after three attempts, got %+v found=%v", result, found)
	}
}
