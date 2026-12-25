package main

import (
	"errors"
	"log"
	"os"

	"minecraft-manager/internal/app"
	"minecraft-manager/internal/config"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/relaunch"
	"minecraft-manager/internal/web"
)

var version = "dev"

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[-] Error cargando configuración global: %v", err)
	}

	i18n.SetLanguage(cfg.Language)

	if len(os.Args) > 1 && os.Args[1] == "serve" {
		err := web.Run(cfg, version, os.Args[2:])
		if errors.Is(err, relaunch.Err) {
			os.Exit(relaunch.Again())
		}
		if err != nil {
			log.Fatalf("[-] %v", err)
		}
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "passwd" {
		os.Exit(app.Passwd(os.Args[2:]))
	}

	if len(os.Args) > 1 && os.Args[1] == "2fa-off" {
		os.Exit(app.TwoFactorOff(os.Args[2:]))
	}

	app.Run(cfg, version)
}
