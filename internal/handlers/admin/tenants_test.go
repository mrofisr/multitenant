package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/mrofisr/multitenant/internal/repository"
	"github.com/stretchr/testify/assert"
)

func setupTestRouter() (*gin.Engine, sqlmock.Sqlmock, *repository.TenantRepo, *repository.DomainRepo, *repository.ResourceRepo, error) {
	gin.SetMode(gin.TestMode)

	db, mock, err := sqlmock.New()
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}

	tenantRepo := repository.NewTenantRepo(db)
	domainRepo := repository.NewDomainRepo(db)
	resourceRepo := repository.NewResourceRepo(db)

	r := gin.New()

	return r, mock, tenantRepo, domainRepo, resourceRepo, nil
}

func TestCreateTenant(t *testing.T) {
	r, mock, tenantRepo, _, _, err := setupTestRouter()
	assert.NoError(t, err)

	r.POST("/tenants", CreateTenant(tenantRepo))

	t.Run("success", func(t *testing.T) {
		reqBody := CreateTenantRequest{Name: "test-tenant"}
		body, _ := json.Marshal(reqBody)

		mock.ExpectQuery(`INSERT INTO tenants \(name\) VALUES \(\$1\) RETURNING id, name, is_active, created_at`).
			WithArgs("test-tenant").
			WillReturnRows(sqlmock.NewRows([]string{"id", "name", "is_active", "created_at"}).
				AddRow("t1", "test-tenant", true, time.Now()))

		req := httptest.NewRequest(http.MethodPost, "/tenants", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("missing_name", func(t *testing.T) {
		reqBody := map[string]string{}
		body, _ := json.Marshal(reqBody)

		req := httptest.NewRequest(http.MethodPost, "/tenants", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

func TestListTenants(t *testing.T) {
	r, mock, tenantRepo, _, _, err := setupTestRouter()
	assert.NoError(t, err)

	r.GET("/tenants", ListTenants(tenantRepo))

	t.Run("success", func(t *testing.T) {
		mock.ExpectQuery(`SELECT id, name, is_active, created_at FROM tenants`).
			WillReturnRows(sqlmock.NewRows([]string{"id", "name", "is_active", "created_at"}).
				AddRow("t1", "test-tenant", true, time.Now()))

		req := httptest.NewRequest(http.MethodGet, "/tenants", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestGetTenant(t *testing.T) {
	r, mock, tenantRepo, _, _, err := setupTestRouter()
	assert.NoError(t, err)

	r.GET("/tenants/:id", GetTenant(tenantRepo))

	t.Run("success", func(t *testing.T) {
		mock.ExpectQuery(`SELECT id, name, is_active, created_at FROM tenants WHERE id = \$1`).
			WithArgs("t1").
			WillReturnRows(sqlmock.NewRows([]string{"id", "name", "is_active", "created_at"}).
				AddRow("t1", "test-tenant", true, time.Now()))

		req := httptest.NewRequest(http.MethodGet, "/tenants/t1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not_found", func(t *testing.T) {
		mock.ExpectQuery(`SELECT id, name, is_active, created_at FROM tenants WHERE id = \$1`).
			WithArgs("nonexistent").
			WillReturnRows(sqlmock.NewRows([]string{"id", "name", "is_active", "created_at"}))

		req := httptest.NewRequest(http.MethodGet, "/tenants/nonexistent", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
