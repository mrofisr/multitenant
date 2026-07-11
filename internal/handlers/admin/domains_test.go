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

func TestCreateDomain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New()
	assert.NoError(t, err)
	defer db.Close()

	domainRepo := repository.NewDomainRepo(db)
	r := gin.New()
	r.POST("/tenants/:id/domains", CreateDomain(domainRepo))

	t.Run("success", func(t *testing.T) {
		reqBody := CreateDomainRequest{Domain: "example.com"}
		body, _ := json.Marshal(reqBody)

		mock.ExpectQuery(`INSERT INTO tenant_domains \(tenant_id, domain\)`).
			WithArgs("t1", "example.com").
			WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "domain", "is_active", "created_at"}).
				AddRow("d1", "t1", "example.com", true, time.Now()))

		req := httptest.NewRequest(http.MethodPost, "/tenants/t1/domains", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("missing_domain", func(t *testing.T) {
		reqBody := map[string]string{}
		body, _ := json.Marshal(reqBody)

		req := httptest.NewRequest(http.MethodPost, "/tenants/t1/domains", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

func TestListTenantDomains(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New()
	assert.NoError(t, err)
	defer db.Close()

	domainRepo := repository.NewDomainRepo(db)
	r := gin.New()
	r.GET("/tenants/:id/domains", ListTenantDomains(domainRepo))

	t.Run("success", func(t *testing.T) {
		mock.ExpectQuery(`SELECT id, tenant_id, domain, is_active, created_at FROM tenant_domains WHERE tenant_id = \$1`).
			WithArgs("t1").
			WillReturnRows(sqlmock.NewRows([]string{"id", "tenant_id", "domain", "is_active", "created_at"}).
				AddRow("d1", "t1", "example.com", true, time.Now()))

		req := httptest.NewRequest(http.MethodGet, "/tenants/t1/domains", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestDeleteDomain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, mock, err := sqlmock.New()
	assert.NoError(t, err)
	defer db.Close()

	domainRepo := repository.NewDomainRepo(db)
	r := gin.New()
	r.DELETE("/domains/:id", DeleteDomain(domainRepo))

	t.Run("success", func(t *testing.T) {
		mock.ExpectExec(`DELETE FROM tenant_domains WHERE id = \$1`).
			WithArgs("d1").
			WillReturnResult(sqlmock.NewResult(0, 1))

		req := httptest.NewRequest(http.MethodDelete, "/domains/d1", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNoContent, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not_found", func(t *testing.T) {
		mock.ExpectExec(`DELETE FROM tenant_domains WHERE id = \$1`).
			WithArgs("nonexistent").
			WillReturnResult(sqlmock.NewResult(0, 0))

		req := httptest.NewRequest(http.MethodDelete, "/domains/nonexistent", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
