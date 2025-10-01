package main

import (
    "fmt"
    "net/http"
    "os"

    "github.com/gin-gonic/gin"
    "github.com/sirupsen/logrus"
)

func getPort() string {
    port := os.Getenv("PORT")
    if port == "" {
        port = "8080"
    }
    return port
}

func main() {
    // Initialize logger
    logger := logrus.New()
    logger.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})

    // Create Gin router
    router := gin.New()
    router.Use(gin.Recovery())
    router.Use(func(c *gin.Context) {
        c.Next()
        status := c.Writer.Status()
        method := c.Request.Method
        path := c.Request.URL.Path
        logger.WithFields(logrus.Fields{
            "status": status,
            "method": method,
            "path":   path,
        }).Info("request completed")
    })

    // Health endpoint
    router.GET("/health", func(c *gin.Context) {
        c.JSON(http.StatusOK, gin.H{"status": "ok"})
    })

    // Start server
    port := getPort()
    addr := fmt.Sprintf(":%s", port)
    logger.WithField("addr", addr).Info("starting server")
    if err := router.Run(addr); err != nil {
        logger.WithError(err).Fatal("server exited with error")
    }
}


