package admin

import (
	"database/sql"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mrofisr/multitenant/internal/repository"
)

type CreateDomainRequest struct {
	Domain string `json:"domain" binding:"required"`
}

func CreateDomain(domainRepo *repository.DomainRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID := c.Param("id")

		var req CreateDomainRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		domain, err := domainRepo.CreateDomain(c.Request.Context(), tenantID, req.Domain)
		if err != nil {
			// Check for unique constraint violation (duplicate domain)
			if err.Error() == "pq: duplicate key value violates unique constraint \"tenant_domains_domain_key\"" {
				c.JSON(http.StatusConflict, gin.H{"error": "domain already exists"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create domain"})
			return
		}

		c.JSON(http.StatusCreated, domain)
	}
}

func ListTenantDomains(domainRepo *repository.DomainRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		tenantID := c.Param("id")

		domains, err := domainRepo.ListTenantDomains(c.Request.Context(), tenantID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list domains"})
			return
		}

		c.JSON(http.StatusOK, domains)
	}
}

func DeleteDomain(domainRepo *repository.DomainRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		domainID := c.Param("id")

		err := domainRepo.DeleteDomain(c.Request.Context(), domainID)
		if err != nil {
			if err == sql.ErrNoRows {
				c.JSON(http.StatusNotFound, gin.H{"error": "domain not found"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete domain"})
			return
		}

		c.Status(http.StatusNoContent)
	}
}
