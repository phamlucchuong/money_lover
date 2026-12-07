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

	categoryGroup := v1.Group("/transaction-categories", auth.JWTAuth(s.cfg, s.log, s.blacklistChecker))
	categoryGroup.POST("", s.categoryHandler.CreateCategory)
	categoryGroup.GET("/tree", s.categoryHandler.GetCategoryTree)
	categoryGroup.GET("", s.categoryHandler.ListCategories)
	categoryGroup.GET("/:id", s.categoryHandler.GetCategory)
	categoryGroup.PUT("/:id", s.categoryHandler.UpdateCategory)
	categoryGroup.DELETE("/:id", s.categoryHandler.DeleteCategory)

	txGroup := v1.Group("/transactions", auth.JWTAuth(s.cfg, s.log, s.blacklistChecker))
	txGroup.POST("", s.txHandler.CreateTransaction)
	txGroup.GET("/summary", s.txHandler.GetSummary)
	txGroup.GET("", s.txHandler.ListTransactions)
	txGroup.GET("/:id", s.txHandler.GetTransaction)
	txGroup.PUT("/:id", s.txHandler.UpdateTransaction)
	txGroup.DELETE("/:id", s.txHandler.DeleteTransaction)

	tgGroup := v1.Group("/telegram", auth.JWTAuth(s.cfg, s.log, s.blacklistChecker))
	tgGroup.POST("/link-code", s.tgHandler.CreateLinkCode)
	tgGroup.GET("/account", s.tgHandler.GetAccount)
	tgGroup.DELETE("/account", s.tgHandler.Unlink)

	// Public: called by Telegram servers, not by users. Authenticity comes
	// from the secret-token header, not JWT (see Handler.Webhook).
	v1.POST("/telegram/webhook", s.tgHandler.Webhook)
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
