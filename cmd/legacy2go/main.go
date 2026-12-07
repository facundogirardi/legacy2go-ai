// legacy2go traduce programas Natural, COBOL y JCL a Go idiomático usando Claude.
//
//	legacy2go translate [-lang natural|cobol|jcl] [-pkg nombre] [-o salida.go] archivo
//	legacy2go detect archivo
//	legacy2go serve [-addr :8080]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/facundogirardi/legacy2go-ai/internal/detect"
	"github.com/facundogirardi/legacy2go-ai/internal/server"
	"github.com/facundogirardi/legacy2go-ai/internal/translator"
)

const usage = `legacy2go - modernización de Natural/COBOL/JCL a Go con IA

Uso:
  legacy2go translate [-lang natural|cobol|jcl] [-pkg nombre] [-o salida.go] <archivo>
  legacy2go detect <archivo>
  legacy2go serve [-addr :8080]

Variables de entorno:
  ANTHROPIC_API_KEY   credencial de la API (o usar "ant auth login")
  LEGACY2GO_MODEL     modelo de Claude (por defecto ` + translator.DefaultModel + `)
  LEGACY2GO_EFFORT    low | medium | high | xhigh | max (por defecto high)
  PORT                puerto del servidor (lo define Cloud Run)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "translate":
		err = runTranslate(os.Args[2:])
	case "detect":
		err = runDetect(os.Args[2:])
	case "serve":
		err = runServe(os.Args[2:])
	case "-h", "--help", "help":
		fmt.Print(usage)
	default:
		err = fmt.Errorf("comando desconocido %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func newTranslator() *translator.Translator {
	return translator.New(translator.NewClaude(os.Getenv("LEGACY2GO_MODEL"), os.Getenv("LEGACY2GO_EFFORT")))
}

func runTranslate(args []string) error {
	fs := flag.NewFlagSet("translate", flag.ExitOnError)
	lang := fs.String("lang", "", "lenguaje de origen (vacío = autodetectar)")
	pkg := fs.String("pkg", "main", "paquete Go destino")
	outPath := fs.String("o", "", "archivo .go de salida (vacío = stdout)")
	_ = fs.Parse(args)
	if fs.NArg() != 1 {
		return errors.New("indicá un archivo de entrada")
	}
	src, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	fmt.Fprintln(os.Stderr, "Traduciendo...")
	res, err := newTranslator().Translate(ctx, translator.Request{
		Source: string(src), Language: detect.Parse(*lang), Package: *pkg,
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(os.Stderr, "\nLenguaje: %s\n\n%s\n\n", res.Language, res.Explanation)
	for _, n := range res.Notes {
		fmt.Fprintln(os.Stderr, "  •", n)
	}
	if !res.Formatted {
		fmt.Fprintln(os.Stderr, "\nAtención: el código generado no pasó go/format:", res.FormatError)
	}
	if *outPath == "" {
		fmt.Print(res.GoCode)
		return nil
	}
	if err := os.WriteFile(*outPath, []byte(res.GoCode), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "\nGrabado en", *outPath)
	return nil
}

func runDetect(args []string) error {
	if len(args) != 1 {
		return errors.New("indicá un archivo de entrada")
	}
	src, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	fmt.Println(detect.Detect(string(src)))
	return nil
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	defaultAddr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		defaultAddr = ":" + p
	}
	addr := fs.String("addr", defaultAddr, "dirección de escucha")
	_ = fs.Parse(args)

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(newTranslator(), log),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()

	log.Info("servidor iniciado", "addr", *addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
