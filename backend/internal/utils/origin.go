package utils

import (
	"net"
	"net/url"
	"strconv"
	"strings"
)

// NormalizeOrigin parses and canonicalizes an HTTP(S) origin string.
// It rejects non-HTTP(S) schemes, missing hosts, userinfo, paths other than
// empty or "/", query strings, fragments, and invalid ports, while lowercasing
// the scheme/host and stripping default ports (:80 for http, :443 for https).
func NormalizeOrigin(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "?#") {
		return "", false
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.User != nil {
		return "", false
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", false
	}

	return formatNormalizedOrigin(parsed.Scheme, parsed.Host)
}

// ExtractOriginFromReferer extracts and normalizes the scheme://host[:port]
// origin from a full HTTP(S) Referer URL, rejecting malformed URLs or userinfo.
func ExtractOriginFromReferer(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}

	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.User != nil {
		return "", false
	}

	return formatNormalizedOrigin(parsed.Scheme, parsed.Host)
}

func formatNormalizedOrigin(rawScheme, rawHost string) (string, bool) {
	scheme := strings.ToLower(strings.TrimSpace(rawScheme))
	if scheme != "http" && scheme != "https" {
		return "", false
	}

	if rawHost == "" || strings.HasSuffix(rawHost, ":") {
		return "", false
	}

	hostURL := url.URL{Scheme: scheme, Host: rawHost}
	hostname := strings.ToLower(hostURL.Hostname())
	if hostname == "" {
		return "", false
	}

	port := hostURL.Port()
	if port != "" {
		portNum, err := strconv.Atoi(port)
		if err != nil || portNum < 1 || portNum > 65535 {
			return "", false
		}
		if (scheme == "http" && portNum == 80) || (scheme == "https" && portNum == 443) {
			port = ""
		} else {
			port = strconv.Itoa(portNum)
		}
	}

	formattedHost := hostname
	if port != "" {
		formattedHost = net.JoinHostPort(hostname, port)
	} else if strings.Contains(hostname, ":") {
		formattedHost = "[" + hostname + "]"
	}

	return scheme + "://" + formattedHost, true
}
