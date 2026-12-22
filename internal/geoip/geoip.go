// Package geoip resolves client IP addresses to ISO country codes using a
// MaxMind GeoLite2 Country compatible MMDB file.
package geoip

import (
	"net"
	"strings"
	"sync"

	"github.com/oschwald/geoip2-golang"
)

var (
	mu     sync.RWMutex
	reader *geoip2.Reader
)

// Init opens the configured MMDB. An empty path disables lookups; a configured
// path that fails to open is a startup error.
func Init(path string) error {
	mu.Lock()
	defer mu.Unlock()
	if reader != nil {
		if err := reader.Close(); err != nil {
			return err
		}
		reader = nil
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	r, err := geoip2.Open(path)
	if err != nil {
		return err
	}
	reader = r
	return nil
}

// Close releases the MMDB reader.
func Close() error {
	mu.Lock()
	defer mu.Unlock()
	if reader == nil {
		return nil
	}
	err := reader.Close()
	reader = nil
	return err
}

// Country returns the ISO country code for the IP, or an empty string when
// GeoIP is disabled, the IP is malformed, private/loopback, or unknown.
func Country(ipStr string) string {
	mu.RLock()
	r := reader
	mu.RUnlock()
	if r == nil {
		return ""
	}
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil || ip.IsPrivate() || ip.IsLoopback() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return ""
	}
	rec, err := r.Country(ip)
	if err != nil || rec == nil {
		return ""
	}
	code := strings.ToUpper(rec.Country.IsoCode)
	if code == "" {
		code = strings.ToUpper(rec.RegisteredCountry.IsoCode)
	}
	return code
}
