package route

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/IceWhaleTech/CasaOS/service"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
)

type healthRepository struct{ service.Repository }

func (healthRepository) Health() service.HealthService { return service.NewHealthService() }

func useHealthService(t *testing.T) {
	previous := service.MyService
	service.MyService = healthRepository{}
	t.Cleanup(func() { service.MyService = previous })
}

func TestJWTIsOnlySkippedForLocalRequests(t *testing.T) {
	useHealthService(t)
	routers := map[string]struct {
		handler http.Handler
		path    string
	}{
		"v1": {InitV1Router(), "/v1/port/state/1"},
		"v2": {InitV2Router(), "/v2/casaos/health/ports"},
	}
	cases := []struct {
		name, remoteAddr, forwardedFor, realIP string
		status                                 int
	}{
		{"local service", "127.0.0.1:1234", "", "", http.StatusOK},
		{"local service over IPv6", "[::1]:1234", "", "", http.StatusOK},
		{"local client through gateway", "127.0.0.1:1234", "127.0.0.1", "", http.StatusOK},
		{"remote client through gateway", "127.0.0.1:1234", "192.168.1.20", "", http.StatusUnauthorized},
		{"remote client through gateway behind a proxy", "127.0.0.1:1234", "192.168.1.20, 127.0.0.1", "", http.StatusUnauthorized},
		{"forged first address through gateway", "127.0.0.1:1234", "127.0.0.1, 192.168.1.20", "", http.StatusUnauthorized},
		{"remote client", "203.0.113.9:1234", "", "", http.StatusUnauthorized},
		{"remote client forging X-Forwarded-For", "203.0.113.9:1234", "127.0.0.1", "", http.StatusUnauthorized},
		{"remote client forging X-Real-IP", "203.0.113.9:1234", "", "127.0.0.1", http.StatusUnauthorized},
	}

	for version, router := range routers {
		for _, c := range cases {
			t.Run(version+"/"+c.name, func(t *testing.T) {
				request := httptest.NewRequest(http.MethodGet, router.path, nil)
				request.RemoteAddr = c.remoteAddr
				request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				if c.forwardedFor != "" {
					request.Header.Set(echo.HeaderXForwardedFor, c.forwardedFor)
				}
				if c.realIP != "" {
					request.Header.Set(echo.HeaderXRealIP, c.realIP)
				}
				response := httptest.NewRecorder()

				router.handler.ServeHTTP(response, request)

				assert.Equal(t, c.status, response.Code)
			})
		}
	}
}

func TestV2AcceptsRequestsWithoutContentType(t *testing.T) {
	useHealthService(t)
	request := httptest.NewRequest(http.MethodGet, "/v2/casaos/health/ports", nil)
	request.RemoteAddr = "127.0.0.1:1234"
	response := httptest.NewRecorder()

	assert.NotPanics(t, func() { InitV2Router().ServeHTTP(response, request) })
	assert.Equal(t, http.StatusOK, response.Code)
}
