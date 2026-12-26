package commands

import (
	"fmt"
	"io"
	"os"
)

var outputWriter io.Writer = os.Stdout

// configura el destino de escritura para la salida de los comandos
func SetOutputWriter(w io.Writer) {
	if w == nil {
		outputWriter = os.Stdout
		return
	}
	outputWriter = w
}

// retorna el destino de escritura activo
func GetOutputWriter() io.Writer {
	if outputWriter == nil {
		return os.Stdout
	}
	return outputWriter
}

// ejecuta una funcion enviando toda la salida del paquete al io.Writer indicado
func WithOutputWriter(w io.Writer, fn func() error) error {
	prev := outputWriter
	SetOutputWriter(w)
	defer func() {
		outputWriter = prev
	}()
	return fn()
}

func outPrintf(format string, args ...any) {
	_, _ = fmt.Fprintf(GetOutputWriter(), format, args...)
}

func outPrintln(args ...any) {
	_, _ = fmt.Fprintln(GetOutputWriter(), args...)
}

func outPrint(args ...any) {
	_, _ = fmt.Fprint(GetOutputWriter(), args...)
}
