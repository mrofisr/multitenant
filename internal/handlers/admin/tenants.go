package admin

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mrofisr/multitenant/internal/repository"
)

type CreateTenantRequest struct {
	Name string `json:"name" binding:"required"`
}

func CreateTenant(tenantRepo *repository.TenantRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req CreateTenantRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		tenant, err := tenantRepo.CreateTenant(c.Request.Context(), req.Name)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create tenant"})
			return
		}

		c.JSON(http.StatusCreated, tenant)
	}
}

func ListTenants(tenantRepo *repository.TenantRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenants, err := tenantRepo.ListTenants(c.Request.Context())
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list tenants"})
			return
		}

		c.JSON(http.StatusOK, tenants)
	}
}

func GetTenant(tenantRepo *repository.TenantRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID := c.Param("id")

		tenant, err := tenantRepo.GetTenantByID(c.Request.Context(), tenantID)
		if err != nil {
			if err == sql.ErrNoRows {
				c.JSON(http.StatusNotFound, gin.H{"error": "tenant not found"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get tenant"})
			return
		}

		c.JSON(http.StatusOK, tenant)
	}
}
