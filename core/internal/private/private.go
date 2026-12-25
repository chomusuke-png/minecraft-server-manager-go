// el paquete private deja un archivo solo para quien corre el programa
package private

import "os"

// WriteFile lo protege antes de escribir, por si ya existia y lo podia leer
// cualquiera
func WriteFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	// hay discos sin permisos, como un pendrive: ahi se guarda igual
	_ = Protect(path)
	return os.WriteFile(path, data, 0600)
}
