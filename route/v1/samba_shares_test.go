package v1_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/common_err"
	v1 "github.com/IceWhaleTech/CasaOS/route/v1"
	"github.com/IceWhaleTech/CasaOS/service"
	model2 "github.com/IceWhaleTech/CasaOS/service/model"
	"github.com/glebarez/sqlite"
	"github.com/labstack/echo/v4"
	"gorm.io/gorm"
	"gotest.tools/assert"
)

type sharesRepository struct {
	service.Repository
	shares service.SharesService
}

func (r sharesRepository) Shares() service.SharesService { return r.shares }

// dbShares uses the real queries, but does not touch the samba configuration of the host.
type dbShares struct {
	service.SharesService
	db *gorm.DB
}

func (s dbShares) CreateShare(share model2.SharesDBModel) { s.db.Create(&share) }

func createShares(t *testing.T, paths ...string) int {
	shares := []model.Shares{}
	for _, path := range paths {
		assert.NilError(t, os.MkdirAll(path, 0o755))
		shares = append(shares, model.Shares{Path: path})
	}
	body, err := json.Marshal(shares)
	assert.NilError(t, err)

	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(string(body)))
	request.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	response := httptest.NewRecorder()
	assert.NilError(t, v1.PostSambaSharesCreate(echo.New().NewContext(request, response)))

	result := model.Result{}
	assert.NilError(t, json.Unmarshal(response.Body.Bytes(), &result))
	return result.Success
}

func TestPostSambaSharesCreateRejectsDuplicatedNames(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{})
	assert.NilError(t, err)
	assert.NilError(t, db.AutoMigrate(&model2.SharesDBModel{}))
	previous := service.MyService
	service.MyService = sharesRepository{shares: dbShares{service.NewSharesService(db), db}}
	defer func() { service.MyService = previous }()

	dir := t.TempDir()
	assert.Equal(t, common_err.SUCCESS, createShares(t, dir+"/disk1/photos"))
	assert.Equal(t, common_err.SUCCESS, createShares(t, dir+"/disk1/music"))
	assert.Equal(t, common_err.SHARE_NAME_ALREADY_EXISTS, createShares(t, dir+"/disk2/photos"))
	assert.Equal(t, common_err.SHARE_NAME_ALREADY_EXISTS, createShares(t, dir+"/disk2/Photos"))
	assert.Equal(t, common_err.SHARE_NAME_ALREADY_EXISTS, createShares(t, dir+"/disk1/video", dir+"/disk2/video"))
}
