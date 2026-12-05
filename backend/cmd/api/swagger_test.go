package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSwaggerEnabled(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := newRouter(nil, nil, true)

	routes := []string{
		"/swagger/index.html",
		"/swagger/doc.json",
	}

	for _, path := range routes {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf(
					"expected status 200 for %s, got %d",
					path,
					rec.Code,
				)
			}
		})
	}
}

func TestSwaggerDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := newRouter(nil, nil, false)

	req := httptest.NewRequest(
		http.MethodGet,
		"/swagger/index.html",
		nil,
	)

	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf(
			"expected status 404 when Swagger is disabled, got %d",
			rec.Code,
		)
	}
}
