package route

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/service"
	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"github.com/hirochachacha/go-smb2"
	"github.com/stretchr/testify/assert"
)

type fakeRepository struct {
	service.Repository
	connections *fakeConnections
}

func (r *fakeRepository) Connections() service.ConnectionsService { return r.connections }
func (r *fakeRepository) System() service.SystemService           { return fakeSystem{} }

type fakeSystem struct{ service.SystemService }

func (fakeSystem) GetDirPath(string) ([]model.Path, error) { return nil, nil }

type fakeConnections struct {
	service.ConnectionsService
	connection model2.ConnectionsDBModel
	unmountErr error
	deleted    []string
	mounted    []string
	updated    int
}

func (c *fakeConnections) GetConnectionByID(id string) model2.ConnectionsDBModel { return c.connection }
func (c *fakeConnections) DeleteConnection(id string)                            { c.deleted = append(c.deleted, id) }
func (c *fakeConnections) GetConnectionsList() []model2.ConnectionsDBModel       { return nil }
func (c *fakeConnections) UpdateConnection(*model2.ConnectionsDBModel)           { c.updated++ }
func (c *fakeConnections) MountSmaba(username, host, directory, port, mountPoint, password string) error {
	c.mounted = append(c.mounted, mountPoint)
	return nil
}
func (c *fakeConnections) UnmountSmaba(mountPoint string) error { return c.unmountErr }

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

	offline := remountSambaConnections([]string{"7"}, true)

	assert.Equal(t, []string{"7"}, offline)
	assert.Empty(t, connections.deleted)
}

// useSambaHost replaces the samba server: answer is called with the number of the attempt.
func useSambaHost(t *testing.T, answer func(attempt int) ([]string, error)) *int {
	attempts := 0
	previous := listSambaShares
	listSambaShares = func(host, port, username, password string) ([]string, error) {
		attempts++
		return answer(attempts)
	}
	t.Cleanup(func() { listSambaShares = previous })
	return &attempts
}

var errOffline = &net.OpError{Op: "dial", Err: errors.New("no route to host")}

func offlineConnection() *fakeConnections {
	return &fakeConnections{connection: model2.ConnectionsDBModel{ID: 7, Username: "user", Host: "nas.test"}}
}

func TestRetryMountsWhenHostComesBack(t *testing.T) {
	connections := offlineConnection()
	useConnections(t, connections)
	attempts := useSambaHost(t, func(attempt int) ([]string, error) {
		if attempt < 3 {
			return nil, errOffline
		}
		return []string{"photos"}, nil
	})

	retrySambaConnections([]string{"7"}, 0)

	assert.Equal(t, 3, *attempts)
	assert.Equal(t, []string{"/mnt/nas.test/photos"}, connections.mounted)
	assert.Equal(t, 1, connections.updated)
}

func TestRetryStopsWhenHostRejectsTheConnection(t *testing.T) {
	connections := offlineConnection()
	useConnections(t, connections)
	attempts := useSambaHost(t, func(attempt int) ([]string, error) {
		if attempt > 5 {
			return nil, nil // do not hang if it insists
		}
		return nil, &smb2.ResponseError{Code: 0xC000006D} // STATUS_LOGON_FAILURE
	})

	retrySambaConnections([]string{"7"}, 0)

	assert.Equal(t, 1, *attempts)
	assert.Empty(t, connections.deleted)
}

func TestRetryDoesNotBringBackDeletedConnections(t *testing.T) {
	connections := offlineConnection()
	useConnections(t, connections)
	useSambaHost(t, func(int) ([]string, error) {
		connections.connection = model2.ConnectionsDBModel{} // deleted by the user meanwhile
		return []string{"photos"}, nil
	})

	retrySambaConnections([]string{"7"}, 0)

	assert.Empty(t, connections.mounted)
	assert.Zero(t, connections.updated)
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
