package test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/maoshuo1988/ctfmarket/offchain-service/internal/web"
	"github.com/stretchr/testify/require"
)

func TestRegisterRoutes_BindsAllEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	api := r.Group("/api")
	web.RegisterRoutes(api)

	table := []struct {
		method string
		path   string
	}{
		{"GET", "/api/auth/nonce"},
		{"POST", "/api/auth/login"},
		{"GET", "/api/auth/me"},
		{"POST", "/api/auth/logout"},
		{"GET", "/api/wallet/mockerc20/balance"},
		{"GET", "/api/unifiedmarket/markets"},
		{"POST", "/api/admin/markets"},
		{"GET", "/api/admin/markets"},
	}

	for _, tc := range table {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, nil)
		r.ServeHTTP(w, req)

		// 不关心业务返回码（依赖 env / rpc / 登录态），只关心路由是否存在。
		require.NotEqualf(t, http.StatusNotFound, w.Code, "%s %s should be registered", tc.method, tc.path)
	}
}

