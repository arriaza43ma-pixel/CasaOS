package route

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/IceWhaleTech/CasaOS/service"
	"github.com/stretchr/testify/assert"
)

type healthRepository struct{ service.Repository }

func (healthRepository) Health() service.HealthService { return service.NewHealthService() }

func TestV2AcceptsRequestsWithoutContentType(t *testing.T) {
	previous := service.MyService
	service.MyService = healthRepository{}
	t.Cleanup(func() { service.MyService = previous })

	request := httptest.NewRequest(http.MethodGet, "/v2/casaos/health/ports", nil)
	request.RemoteAddr = "127.0.0.1:1234"
	response := httptest.NewRecorder()

	assert.NotPanics(t, func() { InitV2Router().ServeHTTP(response, request) })
	assert.Equal(t, http.StatusOK, response.Code)
}
