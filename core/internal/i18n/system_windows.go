package i18n

import (
	"syscall"
	"unsafe"
)

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	getUserPreferredUILanguages = kernel32.NewProc("GetUserPreferredUILanguages")
	getUserDefaultLocaleName    = kernel32.NewProc("GetUserDefaultLocaleName")
)

// muiLanguageName pide los idiomas como nombres ("es-CL") y no como numeros
const muiLanguageName = 0x8

// detectSystemLocales usa los idiomas de la interfaz de windows, que son los que
// sigue el navegador; si no responde, el formato regional del usuario. LANG no
// se mira: git bash y msys lo ponen en ingles aunque windows este en otro idioma
func detectSystemLocales() []string {
	if languages := preferredUILanguages(); len(languages) > 0 {
		return languages
	}
	buffer := make([]uint16, 85)
	if n, _, _ := getUserDefaultLocaleName.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer))); n > 0 {
		return []string{syscall.UTF16ToString(buffer)}
	}
	return nil
}

// preferredUILanguages lee la lista de idiomas, que llega como cadenas
// separadas por ceros y terminada con dos ceros
func preferredUILanguages() []string {
	var count, size uint32
	if ok, _, _ := getUserPreferredUILanguages.Call(muiLanguageName, uintptr(unsafe.Pointer(&count)), 0, uintptr(unsafe.Pointer(&size))); ok == 0 || size == 0 {
		return nil
	}
	buffer := make([]uint16, size)
	if ok, _, _ := getUserPreferredUILanguages.Call(muiLanguageName, uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size))); ok == 0 {
		return nil
	}
	var languages []string
	start := 0
	for i, char := range buffer {
		if char != 0 {
			continue
		}
		if i > start {
			languages = append(languages, syscall.UTF16ToString(buffer[start:i]))
		}
		start = i + 1
	}
	return languages
}
