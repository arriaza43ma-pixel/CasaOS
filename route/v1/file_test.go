package v1_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	v1 "github.com/IceWhaleTech/CasaOS/route/v1"
	"github.com/labstack/echo/v4"
	"gotest.tools/assert"
)

func download(t *testing.T, paths ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, "/v1/batch?files="+url.QueryEscape(strings.Join(paths, ",")), nil)
	response := httptest.NewRecorder()
	assert.NilError(t, v1.GetDownloadFile(echo.New().NewContext(request, response)))
	return response
}

func TestGetDownloadFile(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt")
	assert.NilError(t, os.WriteFile(a, []byte("hello"), 0o600))
	assert.NilError(t, os.WriteFile(b, []byte("world"), 0o600))

	t.Run("a single file is sent as is", func(t *testing.T) {
		assert.Equal(t, "hello", download(t, a).Body.String())
	})
	t.Run("several files are sent as a zip", func(t *testing.T) {
		assert.Assert(t, strings.HasPrefix(download(t, a, b).Body.String(), "PK"))
	})
	t.Run("a directory is sent as a zip", func(t *testing.T) {
		assert.Assert(t, strings.HasPrefix(download(t, dir).Body.String(), "PK"))
	})
}
