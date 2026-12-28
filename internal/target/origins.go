// Package target validates HTTP origins for both monitor creation and probes.
package target

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
)

// Origins matches the entire scheme and authority, including an explicit port.
type Origins map[string]bool

func ParseOrigins(list string) (Origins, error) {
	allowed := Origins{}
	if list == "" {
		return allowed, nil
	}
	for _, s := range strings.Split(list, ",") {
		u, err := parseTarget(strings.TrimSpace(s))
		if err != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery {
			return nil, errors.New("PULSE_ALLOWED_ORIGINS requires comma-separated HTTP(S) origins without paths or credentials")
		}
		allowed[origin(u)] = true
	}
	return allowed, nil
}

func origin(u *url.URL) string { return u.Scheme + "://" + strings.ToLower(u.Host) }

func parseTarget(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		strings.ContainsAny(raw, " #\\") || strings.HasSuffix(u.Host, ":") {
		return nil, errors.New("url must be an absolute HTTP(S) URL without credentials or fragments")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n == 0 {
			return nil, errors.New("invalid URL port")
		}
	}
	return u, nil
}

// Validate accepts paths and queries only on explicitly trusted origins.
func (allowed Origins) Validate(raw string) error {
	u, err := parseTarget(raw)
	if err != nil {
		return err
	}
	if !allowed[origin(u)] {
		return errors.New("url origin is not allowed")
	}
	return nil
}
