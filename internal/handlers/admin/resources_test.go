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

func TestCreateResource(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New()
	assert.NoError(t, err)
	defer db.Close()

	domainRepo := repository.NewDomainRepo(db)
	resourceRepo := repository.NewResourceRepo(db)
	r := gin.New()
	r.POST("/domains/:id/resources", CreateResource(domainRepo, resourceRepo))

	t.Run("success", func(t *testing.T) {
		reqBody := CreateResourceRequest{Host: "backend.local", Port: 8080, PathPrefix: "/api"}
		body, _ := json.Marshal(reqBody)

		mock.ExpectQuery(`SELECT id, tenant_id, domain, is_active, created_at FROM tenant_domains WHERE id = \$1`).
			WithArgs("d1").
			WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "domain", "is_active", "created_at"}).
				AddRow("d1", "t1", "example.com", true, time.Now()))

		mock.ExpectQuery(`INSERT INTO tenant_resources`).
			WithArgs("t1", "d1", "backend.local", 8080, "/api").
			WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "domain_id", "host", "port", "path_prefix", "created_at"}).
				AddRow("r1", "t1", "d1", "backend.local", 8080, "/api", time.Now()))

		req := httptest.NewRequest(http.MethodPost, "/domains/d1/resources", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("missing_host", func(t *testing.T) {
		reqBody := map[string]interface{}{"port": 8080}
		body, _ := json.Marshal(reqBody)

		req := httptest.NewRequest(http.MethodPost, "/domains/d1/resources", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("domain_not_found", func(t *testing.T) {
		reqBody := CreateResourceRequest{Host: "backend.local", Port: 8080}
		body, _ := json.Marshal(reqBody)

		mock.ExpectQuery(`SELECT id, tenant_id, domain, is_active, created_at FROM tenant_domains WHERE id = \$1`).
			WithArgs("nonexistent").
			WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "domain", "is_active", "created_at"}))

		req := httptest.NewRequest(http.MethodPost, "/domains/nonexistent/resources", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestListDomainResources(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New()
	assert.NoError(t, err)
	defer db.Close()

	resourceRepo := repository.NewResourceRepo(db)
	r := gin.New()
	r.GET("/domains/:id/resources", ListDomainResources(resourceRepo))

	t.Run("success", func(t *testing.T) {
		mock.ExpectQuery(`SELECT id, tenant_id, domain_id, host, port, path_prefix, created_at FROM tenant_resources WHERE domain_id = \$1`).
			WithArgs("d1").
			WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "domain_id", "host", "port", "path_prefix", "created_at"}).
				AddRow("r1", "t1", "d1", "backend.local", 8080, "/api", time.Now()))

		req := httptest.NewRequest(http.MethodGet, "/domains/d1/resources", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
