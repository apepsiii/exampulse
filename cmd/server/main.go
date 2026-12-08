package main

import (
	"log"
	"net/http"

	"exampulse/internal/config"
	"exampulse/internal/db"
	"exampulse/internal/handlers"
	"exampulse/internal/middleware"
	"exampulse/internal/models"
	"exampulse/internal/services"
	"exampulse/web"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	defer database.Close()

	if err := db.SeedDefaultAdmin(database, cfg); err != nil {
		log.Fatalf("database seed failed: %v", err)
	}

	router := gin.Default()

	excelService := services.NewExcelService()
	analyzerService := services.NewAnalyzerService()

	healthHandler := handlers.NewHealthHandler(database)
	authHandler := handlers.NewAuthHandler(database, cfg)
	userHandler := handlers.NewUserHandler(database)
	classHandler := handlers.NewClassHandler(database, excelService)
	studentHandler := handlers.NewStudentHandler(database, excelService)
	examHandler := handlers.NewExamHandler(database, excelService, analyzerService)

	api := router.Group("/api")
	{
		api.GET("/health", healthHandler.Check)
		api.POST("/login", authHandler.Login)
		api.POST("/logout", authHandler.Logout)

		protected := api.Group("")
		protected.Use(middleware.AuthRequired(cfg.JWTSecret))
		{
			protected.GET("/me", authHandler.Me)

			// Shared read & template endpoints for teachers and admins
			protected.GET("/classes", classHandler.List)
			protected.GET("/classes/:id/students", studentHandler.ListByClass)
			protected.GET("/classes/:id/template", classHandler.DownloadTemplate)

			// Exam grading & item analysis endpoints
			protected.POST("/exams/generate", examHandler.Generate)
			protected.GET("/exams", examHandler.List)
			protected.GET("/exams/:id", examHandler.GetDetail)
			protected.PATCH("/exams/:id/results/:student_id/essay", examHandler.UpdateEssayScore)
			protected.GET("/exams/:id/export", examHandler.Export)
			protected.DELETE("/exams/:id", examHandler.Delete)

			// Admin-only master data endpoints
			admin := protected.Group("/admin")
			admin.Use(middleware.RequireRole(models.RoleAdmin))
			{
				admin.GET("/users", userHandler.List)
				admin.POST("/users", userHandler.Create)
				admin.POST("/users/:id/reset-password", userHandler.ResetPassword)

				admin.POST("/classes", classHandler.Create)
				admin.PUT("/classes/:id", classHandler.Update)
				admin.DELETE("/classes/:id", classHandler.Delete)

				admin.POST("/classes/:id/students", studentHandler.Create)
				admin.POST("/classes/:id/students/import", studentHandler.Import)
				admin.PUT("/students/:id", studentHandler.Update)
				admin.DELETE("/students/:id", studentHandler.Delete)
			}
		}
	}

	// Serve embedded Bento Box frontend
	router.GET("/", func(c *gin.Context) {
		data, err := web.Assets.ReadFile("index.html")
		if err != nil {
			c.String(http.StatusInternalServerError, "frontend asset missing")
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", data)
	})
	router.GET("/app.js", func(c *gin.Context) {
		data, err := web.Assets.ReadFile("app.js")
		if err != nil {
			c.String(http.StatusNotFound, "app.js not found")
			return
		}
		c.Data(http.StatusOK, "application/javascript; charset=utf-8", data)
	})

	log.Printf("ExamPulse server listening on :%s", cfg.Port)
	if err := router.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
