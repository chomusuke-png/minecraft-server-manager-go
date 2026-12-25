package private

import (
	"syscall"
	"unsafe"
)

const (
	sddlRevision    = 1
	daclInformation = 0x4
	localSystem     = "S-1-5-18"
)

var (
	advapi32           = syscall.NewLazyDLL("advapi32.dll")
	securityDescriptor = advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	setFileSecurity    = advapi32.NewProc("SetFileSecurityW")
)

// en Windows el modo 0600 no hace nada: el archivo hereda los permisos de su
// carpeta, que fuera de la del usuario suele poder leer cualquier cuenta
func Protect(path string) error {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return err
	}
	defer token.Close()
	account, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	owner, err := account.User.Sid.String()
	if err != nil || owner == localSystem {
		// corre como servicio: quien lo instalo se quedaria sin poder abrirlo
		return err
	}

	// P corta lo heredado; SY es el sistema y BA los administradores
	rules, err := syscall.UTF16PtrFromString("D:P(A;;FA;;;SY)(A;;FA;;;BA)(A;;FA;;;" + owner + ")")
	if err != nil {
		return err
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var descriptor syscall.Handle
	if ok, _, err := securityDescriptor.Call(uintptr(unsafe.Pointer(rules)), sddlRevision, uintptr(unsafe.Pointer(&descriptor)), 0); ok == 0 {
		return err
	}
	defer syscall.LocalFree(descriptor)
	if ok, _, err := setFileSecurity.Call(uintptr(unsafe.Pointer(name)), daclInformation, uintptr(descriptor)); ok == 0 {
		return err
	}
	return nil
}
