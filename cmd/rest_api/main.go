package main

import (
	"time"

	"github.com/andrewxyz/go-gin-rest-api/api/server"
	"github.com/andrewxyz/go-gin-rest-api/api/server/routes"
	"github.com/andrewxyz/go-gin-rest-api/configs"
	"github.com/andrewxyz/go-gin-rest-api/internal/app/rest_api/database"
	"github.com/andrewxyz/go-gin-rest-api/internal/app/rest_api/handlers"
	"github.com/andrewxyz/go-gin-rest-api/internal/app/rest_api/repositories"
	"github.com/andrewxyz/go-gin-rest-api/internal/app/rest_api/services"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

func main() {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix

	config := configs.NewConfig()

	client, err := database.NewSQLClient(database.Config{
		DBDriver:          config.Database.DatabaseDriver,
		DBSource:          config.Database.DatabaseSource,
		MaxOpenConns:      25,
		MaxIdleConns:      25,
		ConnMaxIdleTime:   15 * time.Minute,
		ConnectionTimeout: 5 * time.Second,
	})

	if err != nil {
		log.Fatal().Err(err).Msg("Failed to initialize database client")
		return
	}

	defer func() {
		if err := client.Close(); err != nil {
			log.Error().Msgf("Failed to close database client: %v", err)
		}
	}()

	// Initialize repositories
	userRepo := repositories.NewUserRepository(client.DB)

	//Initialize services
	userService := services.NewUserService(userRepo)

	// Pass services to handlers
	userHandler := handlers.NewUserHandler(userService)

	cors := config.CorsNew()

	router := gin.Default()
	router.Use(cors)

	// Register routes
	routes.RegisterPublicEndpoints(router, userHandler)

	srv := server.NewServer(log.Logger, router, config)
	srv.Serve()
}
