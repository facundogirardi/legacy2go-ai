package detect

import "testing"

func TestDetect(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want Language
	}{
		{"vacío", "   ", Unknown},
		{"natural", "DEFINE DATA LOCAL\n1 #I (N3)\nEND-DEFINE\nREAD CLIENTES BY NOMBRE\nEND-READ\nEND\n", Natural},
		{"cobol", "       IDENTIFICATION DIVISION.\n       PROGRAM-ID. HOLA.\n       PROCEDURE DIVISION.\n           DISPLAY 'HOLA'.\n", COBOL},
		{"jcl", "//JOBX    JOB (ACCT),'PRUEBA'\n//PASO1   EXEC PGM=IEFBR14\n//DD1     DD DSN=A.B.C,DISP=SHR\n", JCL},
		{"texto cualquiera", "hola mundo\nesto no es código", Unknown},
		{"una sola pista natural no alcanza", "READ ARCHIVO BY CLAVE\n", Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Detect(tt.src); got != tt.want {
				t.Errorf("Detect() = %q, quería %q", got, tt.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	if Parse(" Natural ") != Natural || Parse("COBOL") != COBOL || Parse("jcl") != JCL {
		t.Fatal("Parse no reconoce los lenguajes soportados")
	}
	if Parse("rpg") != Unknown {
		t.Fatal("Parse debería devolver Unknown para lenguajes no soportados")
	}
}
