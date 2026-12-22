package app

import (
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/web"
)

// Passwd es el comando "msm passwd <usuario>": le pone una contraseña temporal
// a una cuenta del panel, para cuando un administrador olvido la suya. devuelve
// el codigo de salida
func Passwd(args []string) int {
	if len(args) != 1 {
		logx.Error("Uso: msm passwd <usuario>")
		return 2
	}
	password, err := web.ResetPassword(web.UsersPath(), args[0])
	if err != nil {
		logx.Error("No se pudo cambiar la contraseña: %v", err)
		return 1
	}
	logx.Success("Contraseña temporal de %s: %s", args[0], password)
	logx.Detail("El panel le va a pedir que la cambie al entrar, y sus sesiones abiertas se cerraron.")
	return 0
}
