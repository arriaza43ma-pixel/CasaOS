package service

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/codegen/message_bus"
	"go.uber.org/zap"
)

// RegisterEventTypes registers the event types at the message bus, retrying while it is not ready.
// The message bus is not a hard dependency: the caller can go on if this fails.
func RegisterEventTypes(eventTypes []message_bus.EventType, attempts int, interval time.Duration) error {
	var err error
	for i := 0; i < attempts; i++ {
		if i > 0 {
			time.Sleep(interval)
		}
		if err = registerEventTypes(eventTypes); err == nil {
			return nil
		}
		logger.Error("error when trying to register one or more event types - some event type will not be discoverable", zap.Error(err))
	}
	return err
}

func registerEventTypes(eventTypes []message_bus.EventType) error {
	// ask for the client on every attempt, as the address is unknown until the message bus starts
	response, err := MyService.MessageBus().RegisterEventTypesWithResponse(context.Background(), eventTypes)
	if err != nil {
		return err
	}
	if response.StatusCode() != http.StatusOK {
		return fmt.Errorf("message bus answered %s: %s", response.Status(), response.Body)
	}
	return nil
}
