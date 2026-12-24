package route

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/service"
	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"github.com/stretchr/testify/assert"
)

type fakeRepository struct {
	service.Repository
	connections *fakeConnections
}

func (r *fakeRepository) Connections() service.ConnectionsService { return r.connections }

type fakeConnections struct {
	service.ConnectionsService
	connection model2.ConnectionsDBModel
	unmountErr error
	deleted    []string
}

func (c *fakeConnections) GetConnectionByID(id string) model2.ConnectionsDBModel { return c.connection }
func (c *fakeConnections) DeleteConnection(id string)                            { c.deleted = append(c.deleted, id) }
func (c *fakeConnections) UnmountSmaba(mountPoint string) error                  { return c.unmountErr }

func useConnections(t *testing.T, connections *fakeConnections) {
	logger.LogInitConsoleOnly()
	previous := service.MyService
	service.MyService = &fakeRepository{connections: connections}
	t.Cleanup(func() { service.MyService = previous })
}

func TestRemountKeepsConnectionWhenHostIsOffline(t *testing.T) {
	// nothing listens on port 1, so the host behaves as offline
	connections := &fakeConnections{connection: model2.ConnectionsDBModel{ID: 7, Username: "user", Host: "127.0.0.1", Port: "1"}}
	useConnections(t, connections)

	remountSambaConnection("7")

	assert.Empty(t, connections.deleted)
}

func TestReleaseMountPointsNeverDeletesFiles(t *testing.T) {
	for name, unmountErr := range map[string]error{"unmount fails": errors.New("busy"), "unmount succeeds": nil} {
		t.Run(name, func(t *testing.T) {
			useConnections(t, &fakeConnections{unmountErr: unmountErr})
			share := filepath.Join(t.TempDir(), "share")
			data := filepath.Join(share, "photo.jpg")
			assert.NoError(t, os.Mkdir(share, 0o755))
			assert.NoError(t, os.WriteFile(data, []byte("data"), 0o600))

			releaseMountPoints([]model.Path{{Path: share, IsDir: true}})

			assert.FileExists(t, data)
		})
	}
}

func TestReleaseMountPointsRemovesEmptyDirectories(t *testing.T) {
	useConnections(t, &fakeConnections{})
	share := filepath.Join(t.TempDir(), "share")
	assert.NoError(t, os.Mkdir(share, 0o755))

	releaseMountPoints([]model.Path{{Path: share, IsDir: true}})

	assert.NoDirExists(t, share)
}
