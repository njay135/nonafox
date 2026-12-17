package router

import (
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/gin-gonic/gin"
)

func registerNonaRoutes(user *gin.RouterGroup) {
	group := user.Group("/auth/nona", middleware.SessionCookieOriginGuard(), middleware.CriticalRateLimit(), middleware.DisableCache(), middleware.AnonymousRequestBodyLimit(), controller.NonaGuard)
	group.POST("/login", controller.NonaLogin)
	group.POST("/binding", middleware.UserAuth(), controller.NonaBinding)
	group.POST("/bind", middleware.UserAuth(), controller.NonaChangeBinding)
	group.POST("/unbind", middleware.UserAuth(), controller.NonaChangeBinding)
}
