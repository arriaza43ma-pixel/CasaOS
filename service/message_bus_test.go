package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/codegen/message_bus"
	"github.com/IceWhaleTech/CasaOS/common"
	"github.com/stretchr/testify/assert"
)

type busRepository struct {
	Repository
	bus *message_bus.ClientWithResponses
}

func (r busRepository) MessageBus() *message_bus.ClientWithResponses { return r.bus }

func useMessageBus(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	logger.LogInitConsoleOnly()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	bus, err := message_bus.NewClientWithResponses(server.URL)
	assert.NoError(t, err)

	previous := MyService
	MyService = busRepository{bus: bus}
	t.Cleanup(func() { MyService = previous })
	return server
}

func TestRegisterEventTypesSurvivesUnreachableMessageBus(t *testing.T) {
	useMessageBus(t, func(http.ResponseWriter, *http.Request) {}).Close()

	assert.NotPanics(t, func() { assert.Error(t, RegisterEventTypes(common.EventTypes, 2, 0)) })
}

func TestRegisterEventTypesRetriesUntilItSucceeds(t *testing.T) {
	calls := 0
	useMessageBus(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		if calls < 3 {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})

	assert.NoError(t, RegisterEventTypes(common.EventTypes, 10, 0))
	assert.Equal(t, 3, calls)
}

func TestSendFileOperateNotifySurvivesUnreachableMessageBus(t *testing.T) {
	useMessageBus(t, func(http.ResponseWriter, *http.Request) {}).Close()

	assert.NotPanics(t, func() { NewNotifyService(nil).SendFileOperateNotify(true) })
}
