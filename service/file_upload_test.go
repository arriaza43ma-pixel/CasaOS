package service

import (
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/stretchr/testify/assert"
)

const testChunkSize = 4

func uploadChunk(t *testing.T, s *FileUploadService, dir string, number, total int64, content string) error {
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile("file", "a.txt")
	assert.NoError(t, err)
	_, err = part.Write([]byte(content))
	assert.NoError(t, err)
	assert.NoError(t, form.Close())

	request := httptest.NewRequest("POST", "/", body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	_, header, err := request.FormFile("file")
	assert.NoError(t, err)

	return s.UploadFile(nil, dir, number, testChunkSize, int64(len(content)), total, 0, "id", "a.txt", "a.txt", header)
}

func openDescriptors(t *testing.T, path string) int {
	entries, err := os.ReadDir("/proc/self/fd")
	assert.NoError(t, err)
	count := 0
	for _, entry := range entries {
		if target, err := os.Readlink("/proc/self/fd/" + entry.Name()); err == nil && strings.HasPrefix(target, path) {
			count++
		}
	}
	return count
}

func TestUploadFileJoinsChunksAndClosesThem(t *testing.T) {
	logger.LogInitConsoleOnly()
	dir := t.TempDir()
	s := NewFileUploadService()

	assert.NoError(t, uploadChunk(t, s, dir, 2, 3, "efgh"))
	assert.NoError(t, uploadChunk(t, s, dir, 1, 3, "abcd"))
	assert.Equal(t, 0, openDescriptors(t, dir))
	assert.NoError(t, uploadChunk(t, s, dir, 3, 3, "ij"))

	content, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	assert.NoError(t, err)
	assert.Equal(t, "abcdefghij", string(content))
	assert.NoFileExists(t, filepath.Join(dir, "a.txt.tmp"))
}

func TestUploadFileCanRetryAfterRenameFails(t *testing.T) {
	logger.LogInitConsoleOnly()
	dir := t.TempDir()
	target := filepath.Join(dir, "a.txt")
	s := NewFileUploadService()

	assert.NoError(t, os.Mkdir(target, 0o755)) // a file cannot be renamed over a directory
	assert.Error(t, uploadChunk(t, s, dir, 1, 1, "abcd"))

	assert.NoError(t, os.Remove(target))
	assert.NoError(t, uploadChunk(t, s, dir, 1, 1, "abcd"))
	assert.FileExists(t, target)
}

func TestUploadFileRejectsInvalidChunks(t *testing.T) {
	logger.LogInitConsoleOnly()
	for name, chunk := range map[string]struct{ number, total int64 }{
		"chunk zero":         {0, 2},
		"negative chunk":     {-1, 2},
		"chunk over total":   {3, 2},
		"no chunks":          {1, 0},
		"negative total":     {1, -1},
		"unreasonable total": {1, 1 << 62},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			assert.NotPanics(t, func() {
				assert.Error(t, uploadChunk(t, NewFileUploadService(), dir, chunk.number, chunk.total, "abcd"))
			})
			assert.NoFileExists(t, filepath.Join(dir, "a.txt.tmp"))
		})
	}
}

func TestUploadFileContinuesAfterInvalidChunk(t *testing.T) {
	logger.LogInitConsoleOnly()
	dir := t.TempDir()
	s := NewFileUploadService()

	assert.NoError(t, uploadChunk(t, s, dir, 1, 2, "abcd"))
	assert.NotPanics(t, func() {
		assert.Error(t, uploadChunk(t, s, dir, 3, 5, "zzzz")) // different total for the same upload
		assert.Error(t, s.TestChunk(nil, "id", 0))
		assert.Error(t, s.TestChunk(nil, "id", 3))
	})
	assert.NoError(t, s.TestChunk(nil, "id", 1))
	assert.NoError(t, uploadChunk(t, s, dir, 2, 2, "ef"))

	content, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	assert.NoError(t, err)
	assert.Equal(t, "abcdef", string(content))
}
