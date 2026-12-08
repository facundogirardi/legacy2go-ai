# legacy2go-ai

[![CI](https://github.com/facundogirardi/legacy2go-ai/actions/workflows/ci.yml/badge.svg)](https://github.com/facundogirardi/legacy2go-ai/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Claude](https://img.shields.io/badge/LLM-Claude-D97757)
![Cloud Run](https://img.shields.io/badge/deploy-Cloud_Run-4285F4?logo=googlecloud&logoColor=white)

Herramienta de **modernización de mainframe asistida por IA**: toma un programa **Natural/ADABAS**, **COBOL** o **JCL**, explica qué hace y propone una traducción a **Go idiomático**.

Funciona como **CLI** para el día a día del desarrollador y como **API HTTP** lista para desplegar en **Google Cloud Run**.

Ejemplo de uso (la explicación y las notas varían en cada ejecución):

```
$ legacy2go translate -o ctas0010.go examples/CTAS0010.nsp
Traduciendo...

Lenguaje: natural

Lee las cuentas ordenadas por sucursal, descarta saldos negativos y emite un
listado con total por sucursal (corte de control) y total general.

  • Los saldos se manejan en centavos (int64) para evitar errores de redondeo.
  • El acceso a ADABAS se modela con la interfaz CuentaRepository.
  • TODO: confirmar la máscara de edición para importes negativos.

Grabado en ctas0010.go
```

## Por qué

Migrar miles de programas legacy a mano es lento y caro. Un LLM acelera la primera versión, pero sin guardrails produce código que no compila o que cambia la lógica de negocio. `legacy2go-ai` agrega esos guardrails:

| Problema | Cómo lo resuelve |
|---|---|
| Distinguir el lenguaje de entrada | Detección heurística local (`internal/detect`), sin gastar tokens |
| Código generado inválido | Cada respuesta pasa por `go/format`; si no es Go válido se informa en `format_error` |
| Pérdida de lógica de negocio | System prompt con reglas de migración: importes sin `float64`, cortes de control, códigos de retorno |
| Accesos a ADABAS / DB2 / VSAM | Se modelan como interfaces (repositorios) para poder testear el código migrado |
| Respuestas largas y timeouts | Llamadas en *streaming* y `effort` configurable |
| Pedidos rechazados por el modelo | *Fallback* automático del lado del servidor |
| Testear sin consumir la API | El modelo está detrás de una interfaz `Model`; los tests usan un *fake* |

## Arquitectura

```
cmd/legacy2go/          CLI: translate | detect | serve
internal/detect/        detección de Natural / COBOL / JCL por heurísticas
internal/translator/    prompt, llamada al LLM, parseo y validación con go/format
  └── claude.go         adaptador de la API de Claude (SDK oficial de Anthropic para Go)
internal/server/        API HTTP con logging JSON (compatible con Cloud Logging)
examples/               programas de ejemplo
```

```mermaid
flowchart LR
    A[Programa Natural / COBOL / JCL] --> B[detect]
    B --> C[translator]
    C -->|prompt + streaming| D[(Claude API)]
    D --> C
    C --> E[go/format]
    E --> F[Explicación + código Go + notas]
```

## Instalación

Requiere Go 1.27 o superior.

```bash
go install github.com/facundogirardi/legacy2go-ai/cmd/legacy2go@latest
```

Credenciales de Claude:

```bash
ant auth login                  # o bien:
export ANTHROPIC_API_KEY=...
```

## Uso

### CLI

```bash
legacy2go detect examples/INTERES.cbl          # -> cobol
legacy2go translate examples/INTERES.cbl       # imprime el código Go
legacy2go translate -lang natural -pkg cuentas -o cuentas.go examples/CTAS0010.nsp
```

### API HTTP

```bash
legacy2go serve            # escucha en :8080 (o en $PORT)
```

| Método | Ruta | Descripción |
|---|---|---|
| `GET`  | `/healthz` | Estado del servicio |
| `POST` | `/v1/detect` | `{"source": "..."}` → `{"language": "natural"}` |
| `POST` | `/v1/translate` | `{"source": "...", "language": "cobol", "package": "main"}` → explicación, código y notas |

```bash
curl -s localhost:8080/v1/translate \
  -H 'Content-Type: application/json' \
  -d "{\"source\": $(jq -Rs . < examples/INTERES.cbl)}" | jq .
```

Respuesta:

```json
{
  "language": "cobol",
  "explanation": "Calcula el interés simple de un plazo fijo...",
  "go_code": "package main\n\nimport \"fmt\"\n...",
  "notes": ["La tasa se representa en diezmilésimos para mantener la precisión de PIC 9(3)V9(4)."],
  "formatted": true
}
```

### Configuración

| Variable | Por defecto | Descripción |
|---|---|---|
| `LEGACY2GO_MODEL` | `claude-opus-5-5` | Modelo de Claude |
| `LEGACY2GO_EFFORT` | `high` | `low` · `medium` · `high` · `xhigh` · `max` |
| `PORT` | `8080` | Puerto del servidor |

## Despliegue en Google Cloud Run

La imagen se construye en dos etapas y corre sobre **distroless** con usuario no root.

```bash
gcloud secrets create anthropic-api-key --data-file=- <<< "$ANTHROPIC_API_KEY"

gcloud run deploy legacy2go \
  --source . \
  --region us-central1 \
  --no-allow-unauthenticated \
  --timeout 900 \
  --set-secrets ANTHROPIC_API_KEY=anthropic-api-key:latest
```

También está el workflow [`deploy-cloudrun.yml`](.github/workflows/deploy-cloudrun.yml), que despliega desde GitHub Actions con **Workload Identity Federation** (sin claves de cuenta de servicio en el repo).

## Desarrollo

```bash
make test     # tests con -race y cobertura
make lint     # gofmt + go vet
make docker   # imagen local
```

El CI corre formato, `go vet`, tests y build de la imagen en cada push.

## Roadmap

- [ ] Traducción por lotes con la Message Batches API (50 % menos de costo)
- [ ] Generación automática de tests de equivalencia a partir de archivos de entrada/salida reales
- [ ] Soporte de copybooks COBOL y DDMs de ADABAS como contexto
- [ ] Servidor MCP para usarlo desde agentes de codificación

## Flujo de trabajo con Git

- `main` es la rama estable: siempre compila y pasa los tests.
- Cada cambio se hace en una rama corta que sale de `main`, con un prefijo según el tipo: `feat/`, `fix/`, `docs/` o `chore/`.
- Los commits son chicos y describen qué cambia y por qué (por ejemplo, `fix: redondeo de importes negativos`).
- Se abre un Pull Request contra `main`. GitHub Actions corre `gofmt`, `go vet`, los tests con `-race` y cobertura, el build de la CLI y el build de la imagen. Se mergea solo con el CI en verde.

```bash
git switch main && git pull
git switch -c feat/mi-cambio
# cambios + tests; antes de subir, lo mismo que corre el CI:
gofmt -l .          # no tiene que listar nada
go vet ./...
go test -race ./...
git add -A && git commit -m "feat: descripción del cambio"
git push -u origin feat/mi-cambio
gh pr create --fill
```

El despliegue en Cloud Run es **manual**: *Actions → deploy-cloudrun → Run workflow*. Así se elige cuándo publicar una versión nueva.

## Licencia

MIT

<!-- portfolio:start -->
---

### Más proyectos

Este repo forma parte de mi portfolio de **Go, Cloud (GCP), Python e IA aplicada a la modernización mainframe**.

| Proyecto | Qué hace | Stack |
|---|---|---|
| [mainframe-mcp](https://github.com/facundogirardi/mainframe-mcp) | Servidor MCP para que agentes de IA analicen JCL de z/OS | Python · MCP |
| [recordlayout-web](https://github.com/facundogirardi/recordlayout-web) | Diseños de registro COBOL/Natural en la web ([demo](https://recordlayout-web-copognmqpa-uc.a.run.app/#ejemplo=MOVIM.cbl)) | Go · TypeScript · Cloud Run |
| [recordlayout](https://github.com/facundogirardi/recordlayout) | CLI de diseños de registro a JSON/CSV con totales | Go |
| [gcp-mainframe-ingest](https://github.com/facundogirardi/gcp-mainframe-ingest) | Pipeline serverless GCS → Eventarc → Cloud Run → BigQuery con Terraform | Go · GCP |
| [go-scraper](https://github.com/facundogirardi/go-scraper) | Crawler concurrente con CLI y versión web en tiempo real ([demo](https://go-scraper-web-copognmqpa-uc.a.run.app)) | Go · TypeScript · Cloud Run |
| [mfconv](https://github.com/facundogirardi/mfconv) | Conversor de archivos mainframe (EBCDIC, COMP-3) a CSV/JSONL | Rust |
| [go-para-natural](https://github.com/facundogirardi/go-para-natural) | Curso de Go para programadores Natural/ADABAS | Go |

[Perfil de GitHub](https://github.com/facundogirardi) · [CV](https://storage.googleapis.com/cv-facundo-2026/CV-Facundo-Girardi.pdf) · [LinkedIn](https://www.linkedin.com/in/facundo-girardi/)
<!-- portfolio:end -->
