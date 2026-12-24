package xray

import (
	"context"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	statsService "github.com/xtls/xray-core/app/stats/command"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

type testStatsServer struct {
	statsService.UnimplementedStatsServiceServer
	mu    sync.RWMutex
	users []string
	stats []*statsService.Stat
}

func (s *testStatsServer) GetAllOnlineUsers(context.Context, *statsService.GetAllOnlineUsersRequest) (*statsService.GetAllOnlineUsersResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return &statsService.GetAllOnlineUsersResponse{Users: append([]string(nil), s.users...)}, nil
}

func (s *testStatsServer) QueryStats(_ context.Context, req *statsService.QueryStatsRequest) (*statsService.QueryStatsResponse, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	response := &statsService.QueryStatsResponse{}
	for _, stat := range s.stats {
		if req.GetPattern() == "" || strings.Contains(stat.GetName(), req.GetPattern()) {
			response.Stat = append(response.Stat, proto.Clone(stat).(*statsService.Stat))
		}
	}
	return response, nil
}

func (s *testStatsServer) setUsers(users ...string) {
	s.mu.Lock()
	s.users = users
	s.mu.Unlock()
}

func (s *testStatsServer) setStats(stats ...*statsService.Stat) {
	s.mu.Lock()
	s.stats = stats
	s.mu.Unlock()
}

func stat(name string, value int64) *statsService.Stat {
	return &statsService.Stat{Name: name, Value: value}
}

func newStatsFixture(t *testing.T) (*testStatsServer, Manager) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	service := &testStatsServer{}
	statsService.RegisterStatsServiceServer(server, service)
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})
	return service, Manager{BinaryPath: filepath.Join(t.TempDir(), "xray"), APIAddress: listener.Addr().String()}
}

func setPreviousSampleTime(t *testing.T, binary string, ago time.Duration) {
	t.Helper()
	trafficSnapshots.Lock()
	previous, ok := trafficSnapshots.byBinary[binary]
	if !ok {
		trafficSnapshots.Unlock()
		t.Fatal("missing previous traffic sample")
	}
	previous.at = previous.at.Add(-ago)
	trafficSnapshots.byBinary[binary] = previous
	trafficSnapshots.Unlock()
}

func TestOnlineUsersReturnsAllActiveEmails(t *testing.T) {
	service, manager := newStatsFixture(t)
	service.setUsers("one@example.com", "two@example.com")
	users, err := manager.OnlineUsers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 || users[0] != "one@example.com" || users[1] != "two@example.com" {
		t.Fatalf("OnlineUsers() = %#v", users)
	}
}

func TestUserTrafficRatesCalculatesPerUserByteRates(t *testing.T) {
	service, manager := newStatsFixture(t)
	service.setStats(
		stat("user>>>alice>>>traffic>>>uplink", 1000),
		stat("user>>>alice>>>traffic>>>downlink", 2000),
	)
	if rates, ready, err := manager.UserTrafficRates(context.Background()); err != nil || ready || len(rates) != 0 {
		t.Fatalf("first sample = %#v, ready=%v, err=%v", rates, ready, err)
	}
	service.setStats(
		stat("user>>>alice>>>traffic>>>uplink", 3000),
		stat("user>>>alice>>>traffic>>>downlink", 6000),
	)
	setPreviousSampleTime(t, manager.BinaryPath, 2*time.Second)
	rates, ready, err := manager.UserTrafficRates(context.Background())
	if err != nil || !ready {
		t.Fatalf("second sample ready=%v err=%v", ready, err)
	}
	got, ok := rates["alice"]
	if !ok || got.UploadBytesPerSecond < 900 || got.DownloadBytesPerSecond < 1900 {
		t.Fatalf("unexpected Alice rates: %#v (present=%v)", got, ok)
	}
	cached, cachedReady := manager.CachedUserTrafficRates()
	if !cachedReady || cached["alice"] != got {
		t.Fatalf("cached rates = %#v, ready=%v", cached, cachedReady)
	}
}

func TestUserTrafficRatesIgnoresIncompleteSamples(t *testing.T) {
	service, manager := newStatsFixture(t)
	service.setStats()
	if _, ready, err := manager.UserTrafficRates(context.Background()); err != nil || ready {
		t.Fatalf("partial first sample ready=%v err=%v", ready, err)
	}
	service.setStats(
		stat("user>>>bob>>>traffic>>>uplink", 2000),
	)
	if _, ready, err := manager.UserTrafficRates(context.Background()); err != nil || !ready {
		t.Fatalf("second sample ready=%v err=%v", ready, err)
	}
	setPreviousSampleTime(t, manager.BinaryPath, 2*time.Second)
	service.setStats(
		stat("user>>>bob>>>traffic>>>uplink", 4000),
		stat("user>>>bob>>>traffic>>>downlink", 7000),
	)
	rates, ready, err := manager.UserTrafficRates(context.Background())
	if err != nil || !ready {
		t.Fatalf("complete sample ready=%v err=%v", ready, err)
	}
	if _, ok := rates["bob"]; !ok {
		t.Fatalf("expected rate after two complete samples, got %#v", rates)
	}
}

func TestUserTrafficRatesSupportsSingleDirectionUsers(t *testing.T) {
	service, manager := newStatsFixture(t)
	service.setStats(stat("user>>>download-only>>>traffic>>>downlink", 1000))
	if _, ready, err := manager.UserTrafficRates(context.Background()); err != nil || ready {
		t.Fatalf("first sample ready=%v err=%v", ready, err)
	}
	service.setStats(stat("user>>>download-only>>>traffic>>>downlink", 3000))
	setPreviousSampleTime(t, manager.BinaryPath, 2*time.Second)
	rates, ready, err := manager.UserTrafficRates(context.Background())
	if err != nil || !ready {
		t.Fatalf("second sample ready=%v err=%v", ready, err)
	}
	got, ok := rates["download-only"]
	if !ok || got.UploadBytesPerSecond != 0 || got.DownloadBytesPerSecond < 900 {
		t.Fatalf("unexpected one-direction rate: %+v (present=%v)", got, ok)
	}
}

func TestUserTrafficTotalsDefaultsMissingDirectionToZero(t *testing.T) {
	service, manager := newStatsFixture(t)
	service.setStats(
		stat("user>>>alice>>>traffic>>>uplink", 1234),
		stat("user>>>alice>>>traffic>>>downlink", 5678),
		stat("user>>>partial>>>traffic>>>uplink", 9),
		stat("user>>>negative>>>traffic>>>uplink", -1),
		stat("user>>>negative>>>traffic>>>downlink", 2),
		stat("user>>>invalid>>>traffic>>>uplink", -1),
		stat("user>>>invalid>>>traffic>>>downlink", -2),
	)
	totals, err := manager.UserTrafficTotals(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(totals) != 3 {
		t.Fatalf("got totals %#v, want Alice, partial and negative-direction counters", totals)
	}
	if got := totals["alice"]; got.UploadBytes != 1234 || got.DownloadBytes != 5678 {
		t.Fatalf("unexpected Alice totals: %+v", got)
	}
	if got := totals["partial"]; got.UploadBytes != 9 || got.DownloadBytes != 0 {
		t.Fatalf("missing download counter was not treated as zero: %+v", got)
	}
	if got := totals["negative"]; got.UploadBytes != 0 || got.DownloadBytes != 2 {
		t.Fatalf("negative upload counter was not ignored: %+v", got)
	}
	if _, ok := totals["invalid"]; ok {
		t.Fatal("user with no valid traffic counters should be omitted")
	}
}
