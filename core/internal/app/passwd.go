package app

import (
	"minecraft-manager/internal/logx"
	"minecraft-manager/internal/web"
)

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

func TwoFactorOff(args []string) int {
	if len(args) != 1 {
		logx.Error("Uso: msm 2fa-off <usuario>")
		return 2
	}
	if err := web.RemoveTwoFactor(web.UsersPath(), args[0]); err != nil {
		logx.Error("No se pudo quitar la verificación en dos pasos: %v", err)
		return 1
	}
	logx.Success("%s ya puede entrar solo con su contraseña.", args[0])
	return 0
}
