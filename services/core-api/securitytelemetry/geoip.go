package securitytelemetry

import (
	"errors"
	"math"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang"
)

type geoResolver struct {
	mu         sync.RWMutex
	reader     *maxminddb.Reader
	path       string
	modTime    time.Time
	precision  string
	candidates []string
}

type cityRecord struct {
	Country struct {
		ISOCode string            `maxminddb:"iso_code"`
		Names   map[string]string `maxminddb:"names"`
	} `maxminddb:"country"`
	Subdivisions []struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"subdivisions"`
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
	Location struct {
		Latitude       float64 `maxminddb:"latitude"`
		Longitude      float64 `maxminddb:"longitude"`
		AccuracyRadius uint16  `maxminddb:"accuracy_radius"`
	} `maxminddb:"location"`
}

func newGeoResolver(configuredPath, precision string) *geoResolver {
	candidates := []string{}
	if configuredPath != "" {
		candidates = append(candidates, configuredPath)
	}
	for _, candidate := range []string{
		"/usr/share/GeoIP/GeoLite2-City.mmdb",
		"/var/lib/GeoIP/GeoLite2-City.mmdb",
	} {
		if !containsString(candidates, candidate) {
			candidates = append(candidates, candidate)
		}
	}
	return &geoResolver{precision: precision, candidates: candidates}
}

func containsString(values []string, value string) bool {
	for _, existing := range values {
		if filepath.Clean(existing) == filepath.Clean(value) {
			return true
		}
	}
	return false
}

func (r *geoResolver) refresh() (bool, error) {
	var selected string
	var selectedInfo os.FileInfo
	for _, candidate := range r.candidates {
		info, err := os.Lstat(candidate)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return false, err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return false, errors.New("GeoIP database must be a non-symlink regular file")
		}
		selected, selectedInfo = candidate, info
		break
	}
	if selected == "" {
		return false, errors.New("no local GeoIP MMDB database is installed")
	}

	r.mu.RLock()
	unchanged := r.reader != nil && r.path == selected && r.modTime.Equal(selectedInfo.ModTime())
	r.mu.RUnlock()
	if unchanged {
		return true, nil
	}
	reader, err := maxminddb.Open(selected)
	if err != nil {
		return false, err
	}
	if reader.Metadata.DatabaseType == "" {
		reader.Close()
		return false, errors.New("local GeoIP MMDB metadata is invalid")
	}
	r.mu.Lock()
	previous := r.reader
	r.reader = reader
	r.path = selected
	r.modTime = selectedInfo.ModTime()
	r.mu.Unlock()
	if previous != nil {
		_ = previous.Close()
	}
	return true, nil
}

func (r *geoResolver) lookup(ip net.IP) (GeoSource, bool) {
	if !isPublicGeoIP(ip) {
		return GeoSource{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.reader == nil {
		return GeoSource{}, false
	}
	var record cityRecord
	if err := r.reader.Lookup(ip, &record); err != nil || record.Country.ISOCode == "" {
		return GeoSource{}, false
	}
	source := GeoSource{
		CountryCode: record.Country.ISOCode,
		Country:     record.Country.Names["en"],
	}
	if len(record.Subdivisions) > 0 && r.precision != "country" {
		source.Region = record.Subdivisions[0].Names["en"]
	}
	if r.precision == "city" {
		source.City = record.City.Names["en"]
	}
	if validCoordinates(record.Location.Latitude, record.Location.Longitude) {
		grid, minimumRadius := 1.0, 110.0
		switch r.precision {
		case "city":
			grid, minimumRadius = 0.5, 55
		case "country":
			grid, minimumRadius = 5, 500
		}
		latitude := quantize(record.Location.Latitude, grid)
		longitude := quantize(record.Location.Longitude, grid)
		accuracy := math.Max(float64(record.Location.AccuracyRadius), minimumRadius)
		source.Latitude = &latitude
		source.Longitude = &longitude
		source.AccuracyRadiusKM = &accuracy
	}
	return source, true
}

var nonPublicGeoNetworks = mustParseNetworks([]string{
	// IPv4 special-use, carrier-grade NAT, documentation, benchmarking and
	// reserved space that net.IP.IsPrivate does not completely cover.
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
	"169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24",
	"192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
	"224.0.0.0/4", "240.0.0.0/4",
	// IPv6 unspecified/loopback, unique-local, link-local, documentation,
	// multicast and IPv4 translation/discard-only special-use prefixes.
	"::/128", "::1/128", "64:ff9b::/96", "64:ff9b:1::/48",
	"100::/64", "100:0:0:1::/64", "2001::/32", "2001:2::/48", "2001:10::/28",
	"2001:db8::/32", "2002::/16", "3fff::/20", "5f00::/16", "fc00::/7", "fe80::/10", "ff00::/8",
})

func mustParseNetworks(values []string) []*net.IPNet {
	result := make([]*net.IPNet, 0, len(values))
	for _, value := range values {
		_, network, err := net.ParseCIDR(value)
		if err != nil {
			panic("invalid built-in GeoIP exclusion network: " + value)
		}
		result = append(result, network)
	}
	return result
}

func isPublicGeoIP(ip net.IP) bool {
	if ip == nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() ||
		ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return false
	}
	for _, network := range nonPublicGeoNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

// localInterfaceNetworks returns directly attached networks, including a
// host's globally routable IPv6 prefix. Discovery is best-effort: GeoIP still
// has its special-use exclusions if an unusually constrained environment does
// not expose interface metadata.
func localInterfaceNetworks() []*net.IPNet {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	result := make([]*net.IPNet, 0, len(interfaces))
	seen := make(map[string]struct{})
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			_, network, err := net.ParseCIDR(address.String())
			if err != nil || network == nil {
				continue
			}
			key := network.String()
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			result = append(result, network)
		}
	}
	return result
}

func ipInNetworks(ip net.IP, networks []*net.IPNet) bool {
	if ip == nil {
		return false
	}
	for _, network := range networks {
		if network != nil && network.Contains(ip) {
			return true
		}
	}
	return false
}

func geoEnrichmentEligible(ip net.IP, localNetworks []*net.IPNet) bool {
	return isPublicGeoIP(ip) && !ipInNetworks(ip, localNetworks)
}

func validCoordinates(latitude, longitude float64) bool {
	return latitude >= -90 && latitude <= 90 && longitude >= -180 && longitude <= 180 &&
		!(latitude == 0 && longitude == 0)
}

func quantize(value, grid float64) float64 {
	return math.Round(value/grid) * grid
}

func (r *geoResolver) close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.reader == nil {
		return nil
	}
	err := r.reader.Close()
	r.reader = nil
	return err
}
