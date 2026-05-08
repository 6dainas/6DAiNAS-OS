package main

import (
	"fmt"
	"os"

	"github.com/iampmpksamy/6dainas-os/services/analytics/route"
	"github.com/iampmpksamy/6dainas-os/services/analytics/service"
	"github.com/labstack/echo/v4"
)

func main() {
	dbPath := os.Getenv("ANALYTICS_DB")
	if dbPath == "" {
		dbPath = "/var/lib/6dainas-analytics/analytics.db"
	}
	service.InitDB(dbPath)

	port := os.Getenv("ANALYTICS_PORT")
	if port == "" {
		port = "7000"
	}

	e := echo.New()
	e.HideBanner = true
	route.Setup(e)

	addr := fmt.Sprintf(":%s", port)
	if err := e.Start(addr); err != nil {
		e.Logger.Fatal(err)
	}
}
