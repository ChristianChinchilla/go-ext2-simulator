package commands

import (
	"fmt"
	"io"
	"os"
	"sync"
)

var (
	executionMu  sync.Mutex
	outputWriter io.Writer = os.Stdout
)

// configura el destino de escritura para la salida de los comandos
func SetOutputWriter(w io.Writer) {
	executionMu.Lock()
	defer executionMu.Unlock()
	setOutputWriterLocked(w)
}

func setOutputWriterLocked(w io.Writer) {
	if w == nil {
		outputWriter = os.Stdout
		return
	}
	outputWriter = w
}

// retorna el destino de escritura activo (debe llamarse bajo executionMu o desde flujo serializado)
func GetOutputWriter() io.Writer {
	if outputWriter == nil {
		return os.Stdout
	}
	return outputWriter
}

// serializa la ejecucion de un comando protegiendo estado compartido, salida y discos virtuales
func WithOutputWriter(w io.Writer, fn func() error) error {
	executionMu.Lock()
	defer executionMu.Unlock()

	prev := outputWriter
	setOutputWriterLocked(w)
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
