package admin

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/mrofisr/multitenant/internal/repository"
)

type CreateResourceRequest struct {
	Host       string `json:"host" binding:"required"`
	Port       int    `json:"port" binding:"required"`
	PathPrefix string `json:"path_prefix"`
}

func CreateResource(domainRepo *repository.DomainRepo, resourceRepo *repository.ResourceRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		domainID := c.Param("id")

		var req CreateResourceRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		domain, err := domainRepo.GetDomainByID(c.Request.Context(), domainID)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "domain not found"})
			return
		}

		pathPrefix := req.PathPrefix
		if pathPrefix == "" {
			pathPrefix = "/"
		}

		resource, err := resourceRepo.CreateResource(c.Request.Context(), domain.TenantID, domainID, req.Host, req.Port, pathPrefix)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create resource"})
			return
		}

		c.JSON(http.StatusCreated, resource)
	}
}

func ListDomainResources(resourceRepo *repository.ResourceRepo) gin.HandlerFunc {
	return func(c *gin.Context) {
		domainID := c.Param("id")

		resources, err := resourceRepo.ListDomainResources(c.Request.Context(), domainID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list resources"})
			return
		}

		c.JSON(http.StatusOK, resources)
	}
}
