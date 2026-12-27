// Package main is the entry point of tarot.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v3/log"
	"github.com/natholdallas/natools4go/flow"

	"tarot/internal/auth"
	"tarot/internal/conf"
	"tarot/internal/db"
	"tarot/internal/flag"
	"tarot/internal/geoip"
	"tarot/internal/srv"
	"tarot/internal/task"
)

// @title						tarot
// @version					1.0
// @description				tarot backend API for the user app, admin console, and shared config/rate endpoints.
// @securityDefinitions.apikey	ApiKeyAuth
// @in							header
// @name						Authorization
func main() {
	conf.Load()
	flag.PreRun()
	conf.Validate()
	flow.Must(geoip.Init(conf.App.GeoIPDatabase))
	defer func() {
		if err := geoip.Close(); err != nil {
			log.Warn("close geoip: ", err)
		}
	}()
	auth.Setup()
	if conf.Flag.IsCLI() {
		db.ConnectCLI()
	} else {
		db.Connect()
	}
	defer db.Close()
	flag.Run()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	schedule := task.Start()
	defer func() { <-schedule.Stop().Done() }()
	flow.Must(srv.Run(ctx))
}
