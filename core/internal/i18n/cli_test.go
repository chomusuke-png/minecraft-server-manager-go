package i18n

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// textos que llegan al usuario por un camino que el test no sigue, o que no
// son para mostrar: patrones para reconocer la salida de otros programas,
// contenido de archivos y la marca del programa
var notForTranslation = map[string]bool{}

// cliKeys junta todos los textos del CLI que pasan por la traduccion: los
// formatos de logx, lo que va a i18n.S, Printf, Errorf, Translate, Println,
// Mark y Static, las preguntas y los mensajes de error de prompt.Loop y las
// constantes del paquete prompt
func cliKeys(t *testing.T) map[string][]string {
	t.Helper()
	root := ".."
	keys := map[string][]string{}
	fset := token.NewFileSet()

	add := func(expr ast.Expr, where token.Pos) {
		value, ok := stringValue(expr)
		if !ok {
			return
		}
		key := strings.Trim(value, "\n")
		if !hasWords(key) || notForTranslation[key] {
			return
		}
		position := fset.Position(where)
		rel, _ := filepath.Rel(root, position.Filename)
		keys[key] = append(keys[key], filepath.ToSlash(rel)+":"+strconv.Itoa(position.Line))
	}

	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			// el panel y el supervisor usan el catalogo por codigos
			switch info.Name() {
			case "web", "supervisor", "i18n":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		inPrompt := filepath.Base(filepath.Dir(path)) == "prompt"

		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.GenDecl:
				if inPrompt && node.Tok == token.CONST {
					for _, spec := range node.Specs {
						for _, value := range spec.(*ast.ValueSpec).Values {
							add(value, value.Pos())
						}
					}
				}
			case *ast.CallExpr:
				pkg, name := callName(node)
				switch {
				case pkg == "logx" && len(node.Args) > 0:
					add(node.Args[0], node.Pos())
				case pkg == "i18n" && name == "Println":
					for _, arg := range node.Args {
						add(arg, node.Pos())
					}
				case pkg == "i18n" && (name == "NewError" || name == "Wrap"):
					// usan codigos del catalogo del panel, no texto
				case pkg == "i18n" && len(node.Args) > 0:
					add(node.Args[0], node.Pos())
				case pkg == "prompt" && (name == "Loop" || name == "LoopDefault" || name == "YesNo") && len(node.Args) > 1:
					add(node.Args[1], node.Pos())
					collectErrorMessages(node.Args[len(node.Args)-1], add)
				case pkg == "" && (name == "choose" || name == "askYesNo") && len(node.Args) > 1:
					// java y runner preguntan con su propio AskLine
					add(node.Args[1], node.Pos())
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// collectErrorMessages toma el tercer valor de cada return de la funcion que
// valida la respuesta: es el mensaje que prompt.Loop muestra si no sirve
func collectErrorMessages(expr ast.Expr, add func(ast.Expr, token.Pos)) {
	fn, ok := expr.(*ast.FuncLit)
	if !ok {
		return
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if ret, ok := n.(*ast.ReturnStmt); ok && len(ret.Results) == 3 {
			add(ret.Results[2], ret.Pos())
		}
		return true
	})
}

func callName(call *ast.CallExpr) (pkg, name string) {
	switch fun := call.Fun.(type) {
	case *ast.SelectorExpr:
		if ident, ok := fun.X.(*ast.Ident); ok {
			return ident.Name, fun.Sel.Name
		}
	case *ast.Ident:
		return "", fun.Name
	}
	return "", ""
}

// stringValue lee un literal o una suma de literales, como los mensajes largos
// partidos en varias lineas
func stringValue(expr ast.Expr) (string, bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		value, err := strconv.Unquote(e.Value)
		return value, err == nil
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		left, ok := stringValue(e.X)
		if !ok {
			return "", false
		}
		right, ok := stringValue(e.Y)
		return left + right, ok
	case *ast.ParenExpr:
		return stringValue(e.X)
	}
	return "", false
}

var word = regexp.MustCompile(`[A-Za-zÁÉÍÓÚáéíóúñÑ]`)

// hasWords descarta formatos sin texto, como "%v" o "%s: %s". una sola letra
// ya cuenta: "%s y %s" y " (%s a %s)" se traducen
func hasWords(text string) bool {
	return word.MatchString(regexp.MustCompile(`%[-+# 0-9.*\[\]]*[a-zA-Z]`).ReplaceAllString(text, ""))
}

var verb = regexp.MustCompile(`%[-+# 0-9.*]*(\[[0-9]+\])?[a-zA-Z%]`)

// verbs son los %s, %d, %w... de un formato, ordenados: una traduccion puede
// cambiar el orden con %[2]s pero no la cantidad ni el tipo
func verbs(text string) []string {
	found := verb.FindAllString(text, -1)
	for i, v := range found {
		found[i] = regexp.MustCompile(`\[[0-9]+\]`).ReplaceAllString(v, "")
	}
	sort.Strings(found)
	return found
}

func TestCLICatalogsTranslateEveryText(t *testing.T) {
	keys := cliKeys(t)
	if len(keys) < 100 {
		t.Fatalf("encontro solo %d textos: el recorrido del codigo se rompio", len(keys))
	}

	for language, catalog := range cliCatalogs {
		var missing []string
		for key, places := range keys {
			translated, ok := catalog[key]
			if !ok {
				missing = append(missing, key)
				continue
			}
			if !slices.Equal(verbs(translated), verbs(key)) {
				t.Errorf("%s: %q usa %v y el original %v (%s)", language, translated, verbs(translated), verbs(key), places[0])
			}
		}
		for key := range catalog {
			if _, used := keys[key]; !used {
				t.Errorf("%s: sobra %q, ya no esta en el codigo", language, key)
			}
		}

		if len(missing) == 0 {
			continue
		}
		sort.Strings(missing)
		// MSM_DUMP_MISSING=archivo.json escribe los que faltan, para traducirlos
		if dump := os.Getenv("MSM_DUMP_MISSING"); dump != "" {
			pending := map[string]string{}
			for _, key := range missing {
				pending[key] = ""
			}
			data, _ := json.MarshalIndent(pending, "", "    ")
			if err := os.WriteFile(dump, data, 0644); err != nil {
				t.Fatal(err)
			}
		}
		for _, key := range missing {
			t.Errorf("%s: falta traducir %q (%s)", language, key, keys[key][0])
		}
	}
}

func TestTranslateKeepsSurroundingNewlines(t *testing.T) {
	cliCatalogs["xx"] = map[string]string{"Hola %s": "Hello %s"}
	defer delete(cliCatalogs, "xx")
	current.Store("xx")
	defer current.Store(Default)

	if got := Translate("\nHola %s\n"); got != "\nHello %s\n" {
		t.Errorf("got %q", got)
	}
	if got := S("Hola %s", "mundo"); got != "Hello mundo" {
		t.Errorf("got %q", got)
	}
	if got := Translate("sin traduccion"); got != "sin traduccion" {
		t.Errorf("lo que falta deberia quedar en español, got %q", got)
	}
	if err := Static("Hola %s"); err.Error() != "Hello %s" {
		t.Errorf("Static deberia traducirse al mostrarse, got %q", err.Error())
	}
}

func TestSetLanguageNormalizes(t *testing.T) {
	defer SetLanguage(Default)
	SetLanguage("EN-us")
	if Language() != "en" {
		t.Errorf("got %q", Language())
	}
	SetLanguage("fr")
	if Language() != Default {
		t.Errorf("un idioma sin catalogo deberia volver al default, got %q", Language())
	}
}
