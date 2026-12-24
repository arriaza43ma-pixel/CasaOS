package v2

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
)

func TestPostUploadFileAnswersBadRequestForInvalidChunk(t *testing.T) {
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	for name, value := range map[string]string{
		"path": t.TempDir(), "identifier": "id", "filename": "a.txt", "relativePath": "a.txt",
		"chunkNumber": "0", "totalChunks": "1", "chunkSize": "4", "currentChunkSize": "4", "totalSize": "4",
	} {
		assert.NoError(t, form.WriteField(name, value))
	}
	_, err := form.CreateFormFile("file", "a.txt")
	assert.NoError(t, err)
	assert.NoError(t, form.Close())

	request := httptest.NewRequest(http.MethodPost, "/", body)
	request.Header.Set(echo.HeaderContentType, form.FormDataContentType())
	response := httptest.NewRecorder()

	assert.NotPanics(t, func() {
		assert.NoError(t, NewCasaOS().PostUploadFile(echo.New().NewContext(request, response)))
	})
	assert.Equal(t, http.StatusBadRequest, response.Code)
}
