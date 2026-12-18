package main

import (
	"log"
	"os"

	"minecraft-manager/internal/app"
	"minecraft-manager/internal/config"
	"minecraft-manager/internal/web"
)

var version = "dev"

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("[-] Error cargando configuración global: %v", err)
	}

	// "msm serve" levanta el panel web; sin argumentos sigue el menu de siempre
	if len(os.Args) > 1 && os.Args[1] == "serve" {
		if err := web.Run(cfg, version, os.Args[2:]); err != nil {
			log.Fatalf("[-] %v", err)
		}
		return
	}

	app.Run(cfg, version)
}
