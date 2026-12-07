// Package detect identifica el lenguaje de un programa legacy a partir de su código fuente.
package detect

import (
	"regexp"
	"strings"
)

// Language es un lenguaje fuente soportado.
type Language string

const (
	Unknown Language = "unknown"
	Natural Language = "natural"
	COBOL   Language = "cobol"
	JCL     Language = "jcl"
)

// Valid indica si el lenguaje es uno de los soportados para traducir.
func (l Language) Valid() bool {
	switch l {
	case Natural, COBOL, JCL:
		return true
	}
	return false
}

// Parse convierte un texto (por ejemplo, un flag de la CLI) en Language.
func Parse(s string) Language {
	l := Language(strings.ToLower(strings.TrimSpace(s)))
	if l.Valid() {
		return l
	}
	return Unknown
}

var (
	jclLine      = regexp.MustCompile(`(?m)^//[A-Z0-9$#@]{0,8}\s+(JOB|EXEC|DD)\b`)
	cobolDivs    = regexp.MustCompile(`(?mi)^.{0,7}\s*(IDENTIFICATION|PROCEDURE|DATA|ENVIRONMENT)\s+DIVISION\s*\.`)
	naturalHints = []*regexp.Regexp{
		regexp.MustCompile(`(?mi)^\s*DEFINE\s+DATA\b`),
		regexp.MustCompile(`(?mi)^\s*END-DEFINE\b`),
		regexp.MustCompile(`(?mi)^\s*(READ|FIND)\s+\S+\s+(BY|WITH)\b`),
		regexp.MustCompile(`(?mi)^\s*(CALLNAT|FETCH|DECIDE\s+(ON|FOR))\b`),
		regexp.MustCompile(`(?mi)^\s*END-(READ|FIND|DECIDE|IF|FOR|REPEAT)\b`),
	}
)

// Detect devuelve el lenguaje más probable del código fuente.
// Usa heurísticas simples: es rápido y no requiere llamar al modelo.
func Detect(src string) Language {
	if strings.TrimSpace(src) == "" {
		return Unknown
	}
	if len(jclLine.FindAllString(src, 2)) >= 1 && strings.HasPrefix(strings.TrimSpace(src), "//") {
		return JCL
	}
	if cobolDivs.MatchString(src) {
		return COBOL
	}
	hits := 0
	for _, re := range naturalHints {
		if re.MatchString(src) {
			hits++
		}
	}
	if hits >= 2 {
		return Natural
	}
	return Unknown
}
