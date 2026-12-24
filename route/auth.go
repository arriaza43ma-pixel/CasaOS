package route

import (
	"net"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
)

// isLocalRequest reports whether a request comes from this host, and so may skip JWT.
//
// Both sources are needed: forwarding headers can be forged by whoever connects directly,
// while every request proxied by the gateway has a loopback remote address.
func isLocalRequest(r *http.Request) bool {
	remoteIP, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !isLoopback(remoteIP) {
		return false
	}

	for _, name := range []string{echo.HeaderXForwardedFor, echo.HeaderXRealIP} {
		for _, value := range r.Header.Values(name) {
			for _, ip := range strings.Split(value, ",") {
				if !isLoopback(strings.Trim(strings.TrimSpace(ip), "[]")) {
					return false
				}
			}
		}
	}
	return true
}

func isLoopback(ip string) bool {
	return ip == "127.0.0.1" || ip == "::1"
}
