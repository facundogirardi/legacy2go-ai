// Package translator traduce programas legacy (Natural, COBOL, JCL) a Go idiomático usando un LLM.
package translator

import (
	"context"
	"errors"
	"fmt"
	"go/format"
	"regexp"
	"strings"

	"github.com/facundogirardi/legacy2go-ai/internal/detect"
)

// MaxSourceBytes limita el tamaño del programa de entrada.
const MaxSourceBytes = 200_000

// ErrEmptySource se devuelve cuando no hay código para traducir.
var ErrEmptySource = errors.New("el código fuente está vacío")

// Request es un pedido de traducción.
type Request struct {
	Source   string          `json:"source"`
	Language detect.Language `json:"language,omitempty"` // vacío = autodetectar
	Package  string          `json:"package,omitempty"`  // paquete Go destino; por defecto "main"
}

// Result es la traducción resultante.
type Result struct {
	Language    detect.Language `json:"language"`
	Explanation string          `json:"explanation"`
	GoCode      string          `json:"go_code"`
	Notes       []string        `json:"notes,omitempty"`
	Formatted   bool            `json:"formatted"` // true si el código pasó go/format
	FormatError string          `json:"format_error,omitempty"`
}

// Model es la abstracción mínima del LLM: recibe un system prompt y un mensaje y devuelve texto.
// Permite testear sin llamar a la API.
type Model interface {
	Complete(ctx context.Context, system, user string) (string, error)
}

// Translator orquesta detección, prompt, llamada al modelo y post-proceso.
type Translator struct {
	model Model
}

// New crea un Translator.
func New(m Model) *Translator { return &Translator{model: m} }

// Translate traduce el programa del pedido.
func (t *Translator) Translate(ctx context.Context, req Request) (Result, error) {
	src := strings.TrimSpace(req.Source)
	if src == "" {
		return Result{}, ErrEmptySource
	}
	if len(src) > MaxSourceBytes {
		return Result{}, fmt.Errorf("el código fuente supera el máximo de %d bytes", MaxSourceBytes)
	}
	lang := req.Language
	if lang == "" || lang == detect.Unknown {
		lang = detect.Detect(src)
	}
	if !lang.Valid() {
		return Result{}, fmt.Errorf("no se pudo detectar el lenguaje; indicalo explícitamente (natural, cobol o jcl)")
	}
	pkg := req.Package
	if pkg == "" {
		pkg = "main"
	}

	out, err := t.model.Complete(ctx, systemPrompt, userPrompt(lang, pkg, src))
	if err != nil {
		return Result{}, fmt.Errorf("llamada al modelo: %w", err)
	}
	res := parseResponse(out)
	res.Language = lang
	if res.GoCode == "" {
		return res, errors.New("el modelo no devolvió un bloque de código Go")
	}
	if formatted, ferr := format.Source([]byte(res.GoCode)); ferr != nil {
		res.FormatError = ferr.Error()
	} else {
		res.GoCode = string(formatted)
		res.Formatted = true
	}
	return res, nil
}

const systemPrompt = `Sos un ingeniero senior especializado en modernización de mainframe.
Traducís programas Natural/ADABAS, COBOL y JCL a Go idiomático y mantenible.

Reglas:
- Conservá exactamente la lógica de negocio: validaciones, cortes de control, redondeos y códigos de retorno.
- Usá tipos de Go claros (structs para registros, errores en lugar de códigos mágicos cuando corresponda).
- Para importes usá enteros en centavos o un tipo decimal; nunca float64.
- Los accesos a ADABAS/DB2/VSAM se modelan como interfaces (repositorios) para poder testear.
- Si algo del original es ambiguo, no inventes: dejalo como TODO y mencionalo en las notas.

Formato de respuesta, en este orden y sin texto adicional:
## Explicación
(qué hace el programa original, en pocas líneas)
## Código Go
` + "```go" + `
(un único archivo Go completo y compilable)
` + "```" + `
## Notas
- (decisiones de diseño, supuestos y TODOs, una por línea)`

func userPrompt(lang detect.Language, pkg, src string) string {
	return fmt.Sprintf("Lenguaje de origen: %s\nPaquete Go destino: %s\n\n<programa>\n%s\n</programa>", lang, pkg, src)
}

var goBlock = regexp.MustCompile("(?s)```(?:go|golang)\\s*\\n(.*?)```")

// parseResponse separa la respuesta del modelo en explicación, código y notas.
func parseResponse(out string) Result {
	var r Result
	if m := goBlock.FindStringSubmatch(out); m != nil {
		r.GoCode = strings.TrimSpace(m[1]) + "\n"
	}
	r.Explanation = section(out, "## Explicación")
	for _, line := range strings.Split(section(out, "## Notas"), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-"))
		if line != "" {
			r.Notes = append(r.Notes, line)
		}
	}
	return r
}

// section devuelve el texto entre un encabezado "## X" y el siguiente "## ".
func section(s, header string) string {
	i := strings.Index(s, header)
	if i < 0 {
		return ""
	}
	rest := s[i+len(header):]
	if j := strings.Index(rest, "\n## "); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}
