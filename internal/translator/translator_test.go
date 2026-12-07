package translator

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/facundogirardi/legacy2go-ai/internal/detect"
)

type fakeModel struct {
	out        string
	err        error
	gotSystem  string
	gotUser    string
	calledOnce bool
}

func (f *fakeModel) Complete(_ context.Context, system, user string) (string, error) {
	f.gotSystem, f.gotUser, f.calledOnce = system, user, true
	return f.out, f.err
}

const naturalSrc = `DEFINE DATA LOCAL
1 #TOTAL (P11.2)
END-DEFINE
READ MOVIMIENTOS BY FECHA
  ADD IMPORTE TO #TOTAL
END-READ
WRITE #TOTAL
END`

const respuestaModelo = "## Explicación\nSuma los importes de MOVIMIENTOS.\n\n## Código Go\n```go\npackage main\nimport \"fmt\"\nfunc main(){fmt.Println(0)}\n```\n\n## Notas\n- Importes en centavos.\n- TODO: definir el repositorio de MOVIMIENTOS.\n"

func TestTranslate_OK(t *testing.T) {
	m := &fakeModel{out: respuestaModelo}
	res, err := New(m).Translate(context.Background(), Request{Source: naturalSrc})
	if err != nil {
		t.Fatal(err)
	}
	if res.Language != detect.Natural {
		t.Errorf("lenguaje = %q", res.Language)
	}
	if !res.Formatted || !strings.Contains(res.GoCode, "func main() {") {
		t.Errorf("el código no quedó formateado:\n%s", res.GoCode)
	}
	if res.Explanation != "Suma los importes de MOVIMIENTOS." {
		t.Errorf("explicación = %q", res.Explanation)
	}
	if len(res.Notes) != 2 {
		t.Errorf("notas = %v", res.Notes)
	}
	if !strings.Contains(m.gotUser, "Lenguaje de origen: natural") || !strings.Contains(m.gotUser, "Paquete Go destino: main") {
		t.Errorf("prompt inesperado: %s", m.gotUser)
	}
}

func TestTranslate_CodigoInvalidoNoFalla(t *testing.T) {
	m := &fakeModel{out: "## Código Go\n```go\npackage main\nfunc main( {\n```"}
	res, err := New(m).Translate(context.Background(), Request{Source: naturalSrc, Language: detect.Natural})
	if err != nil {
		t.Fatal(err)
	}
	if res.Formatted || res.FormatError == "" {
		t.Error("se esperaba un error de formato reportado en el resultado")
	}
}

func TestTranslate_Errores(t *testing.T) {
	ctx := context.Background()
	if _, err := New(&fakeModel{}).Translate(ctx, Request{Source: "  "}); !errors.Is(err, ErrEmptySource) {
		t.Errorf("vacío: %v", err)
	}
	m := &fakeModel{}
	if _, err := New(m).Translate(ctx, Request{Source: "texto libre"}); err == nil || m.calledOnce {
		t.Error("lenguaje desconocido: debería fallar sin llamar al modelo")
	}
	if _, err := New(&fakeModel{err: errors.New("timeout")}).Translate(ctx, Request{Source: naturalSrc}); err == nil {
		t.Error("debería propagar el error del modelo")
	}
	if _, err := New(&fakeModel{out: "sin código"}).Translate(ctx, Request{Source: naturalSrc}); err == nil {
		t.Error("debería fallar si no hay bloque Go")
	}
}
