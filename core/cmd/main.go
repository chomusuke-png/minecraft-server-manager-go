package main

import (
	"log"
	"os"

	"minecraft-manager/internal/app"
	"minecraft-manager/internal/config"
	"minecraft-manager/internal/i18n"
	"minecraft-manager/internal/web"
)

var version = "dev"

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[-] Error cargando configuración global: %v", err)
	}

	i18n.SetLanguage(cfg.Language)

	// "msm serve" levanta el panel web; sin argumentos sigue el menu de siempre
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		if err := web.Run(cfg, version, os.Args[2:]); err != nil {
			log.Fatalf("[-] %v", err)
		}
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "passwd" {
		os.Exit(app.Passwd(os.Args[2:]))
	}

	app.Run(cfg, version)
}
