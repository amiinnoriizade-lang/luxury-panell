package telemetry

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Snapshot struct {
	Hostname      string    `json:"hostname"`
	OS            string    `json:"os"`
	CPUPercent    float64   `json:"cpu_percent"`
	MemoryTotal   int64     `json:"memory_total_bytes"`
	MemoryUsed    int64     `json:"memory_used_bytes"`
	MemoryPercent float64   `json:"memory_percent"`
	DiskTotal     int64     `json:"disk_total_bytes"`
	DiskUsed      int64     `json:"disk_used_bytes"`
	DiskPercent   float64   `json:"disk_percent"`
	NetworkRx     uint64    `json:"network_rx_bytes"`
	NetworkTx     uint64    `json:"network_tx_bytes"`
	UptimeSeconds float64   `json:"uptime_seconds"`
	PublicIP      string    `json:"public_ip,omitempty"`
	City          string    `json:"city,omitempty"`
	Country       string    `json:"country,omitempty"`
	CountryCode   string    `json:"country_code,omitempty"`
	CollectedAt   time.Time `json:"collected_at"`
}

type geoResult struct {
	IP          string `json:"ip"`
	City        string `json:"city"`
	Country     string `json:"country_name"`
	CountryCode string `json:"country_code"`
}

var geoCache struct {
	sync.Mutex
	value   geoResult
	expires time.Time
}

func Collect(ctx context.Context) Snapshot {
	result := Snapshot{CollectedAt: time.Now().UTC()}
	result.Hostname, _ = os.Hostname()
	result.OS = operatingSystem()
	result.CPUPercent = cpuPercent(ctx)
	result.MemoryTotal, result.MemoryUsed = memoryUsage()
	if result.MemoryTotal > 0 {
		result.MemoryPercent = percentage(result.MemoryUsed, result.MemoryTotal)
	}
	result.DiskTotal, result.DiskUsed = diskUsage("/")
	if result.DiskTotal > 0 {
		result.DiskPercent = percentage(result.DiskUsed, result.DiskTotal)
	}
	result.NetworkRx, result.NetworkTx = networkUsage()
	result.UptimeSeconds = systemUptime()
	geo := lookupGeo(ctx)
	result.PublicIP, result.City, result.Country, result.CountryCode = geo.IP, geo.City, geo.Country, strings.ToUpper(geo.CountryCode)
	return result
}

func percentage(used, total int64) float64 {
	if total <= 0 {
		return 0
	}
	value := float64(used) * 100 / float64(total)
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

func cpuTimes() (idle, total uint64, err error) {
	file, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		return 0, 0, errors.New("cpu statistics unavailable")
	}
	fields := strings.Fields(scanner.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, errors.New("invalid cpu statistics")
	}
	for index, field := range fields[1:] {
		value, parseErr := strconv.ParseUint(field, 10, 64)
		if parseErr != nil {
			return 0, 0, parseErr
		}
		total += value
		if index == 3 || index == 4 {
			idle += value
		}
	}
	return idle, total, nil
}

func cpuPercent(ctx context.Context) float64 {
	idleA, totalA, err := cpuTimes()
	if err != nil {
		return 0
	}
	timer := time.NewTimer(160 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return 0
	case <-timer.C:
	}
	idleB, totalB, err := cpuTimes()
	if err != nil || totalB <= totalA {
		return 0
	}
	totalDelta, idleDelta := totalB-totalA, idleB-idleA
	if idleDelta > totalDelta {
		return 0
	}
	return percentage(int64(totalDelta-idleDelta), int64(totalDelta))
}

func memoryUsage() (total, used int64) {
	file, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0
	}
	defer file.Close()
	values := map[string]int64{}
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) >= 2 && (fields[0] == "MemTotal:" || fields[0] == "MemAvailable:") {
			value, parseErr := strconv.ParseInt(fields[1], 10, 64)
			if parseErr == nil {
				values[fields[0]] = value * 1024
			}
		}
	}
	total = values["MemTotal:"]
	available := values["MemAvailable:"]
	if total > 0 && available <= total {
		used = total - available
	}
	return total, used
}

func diskUsage(path string) (total, used int64) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0
	}
	total = int64(stat.Blocks) * int64(stat.Bsize)
	used = int64(stat.Blocks-stat.Bfree) * int64(stat.Bsize)
	return total, used
}

func systemUptime() float64 {
	data, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return 0
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || value < 0 {
		return 0
	}
	return value
}

func networkUsage() (rx, tx uint64) {
	file, err := os.Open("/proc/net/dev")
	if err != nil {
		return 0, 0
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.Contains(line, ":") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if strings.TrimSpace(parts[0]) == "lo" {
			continue
		}
		fields := strings.Fields(parts[1])
		if len(fields) < 9 {
			continue
		}
		in, errIn := strconv.ParseUint(fields[0], 10, 64)
		out, errOut := strconv.ParseUint(fields[8], 10, 64)
		if errIn == nil {
			rx += in
		}
		if errOut == nil {
			tx += out
		}
	}
	return rx, tx
}

func operatingSystem() string {
	file, err := os.Open("/etc/os-release")
	if err != nil {
		return runtime.GOOS
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			value := strings.TrimPrefix(line, "PRETTY_NAME=")
			value = strings.Trim(value, "\"")
			if value != "" {
				return value
			}
		}
	}
	return runtime.GOOS
}

func lookupGeo(ctx context.Context) geoResult {
	geoCache.Lock()
	if time.Now().Before(geoCache.expires) {
		value := geoCache.value
		geoCache.Unlock()
		return value
	}
	geoCache.Unlock()

	requestCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, "https://ipapi.co/json/", nil)
	if err != nil {
		return geoResult{}
	}
	response, err := (&http.Client{Timeout: 1500 * time.Millisecond}).Do(req)
	if err != nil {
		return geoResult{}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return geoResult{}
	}
	var value geoResult
	if json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&value) != nil {
		return geoResult{}
	}

	geoCache.Lock()
	geoCache.value = value
	geoCache.expires = time.Now().Add(30 * time.Minute)
	geoCache.Unlock()
	return value
}
