package server

import (
	"net/http"

	"chuongpl/quan-ly-chi-tieu/internal/feature/auth"

	"github.com/labstack/echo/v5"
)

func (s *Server) SetupRoutes() {
	s.echo.GET("/health", s.healthCheck)

	v1 := s.echo.Group("/api/v1")

	authGroup := v1.Group("/auth")
	authGroup.POST("/register", s.authHandler.Register)
	authGroup.POST("/login", s.authHandler.Login)
	authGroup.POST("/refresh", s.authHandler.RefreshToken)
	authGroup.POST("/logout", s.authHandler.Logout, auth.JWTAuth(s.cfg, s.log, s.blacklistChecker))

	userGroup := v1.Group("/users", auth.JWTAuth(s.cfg, s.log, s.blacklistChecker))
	userGroup.GET("", s.userHandler.GetAllUsers)
	userGroup.GET("/:id", s.userHandler.GetUserByID)
	userGroup.PUT("/:id", s.userHandler.UpdateUser)
	userGroup.DELETE("/:id", s.userHandler.DeleteUser)

	walletGroup := v1.Group("/wallets", auth.JWTAuth(s.cfg, s.log, s.blacklistChecker))
	walletGroup.POST("", s.walletHandler.CreateWallet)
	walletGroup.GET("/summary", s.walletHandler.GetSummary)
	walletGroup.POST("/transfer", s.walletHandler.Transfer)
	walletGroup.GET("", s.walletHandler.ListWallets)
	walletGroup.GET("/:id", s.walletHandler.GetWallet)
	walletGroup.PUT("/:id", s.walletHandler.UpdateWallet)
	walletGroup.DELETE("/:id", s.walletHandler.DeleteWallet)
	walletGroup.POST("/:id/freeze", s.walletHandler.FreezeWallet)
	walletGroup.POST("/:id/unfreeze", s.walletHandler.UnfreezeWallet)
}

func (s *Server) healthCheck(c *echo.Context) error {
	ctx := c.Request().Context()

	sqlDB, err := s.gormDB.DB()
	if err != nil {
		return c.JSON(http.StatusServiceUnavailable, map[string]string{
			"status":   "unhealthy",
			"database": err.Error(),
		})
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return c.JSON(http.StatusServiceUnavailable, map[string]string{
			"status":   "unhealthy",
			"database": err.Error(),
		})
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "healthy"})
}
