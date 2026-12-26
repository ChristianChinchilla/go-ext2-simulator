package commands

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandsWriteToCustomWriterAndReturnErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	resetGlobalStateForTest()
	t.Cleanup(resetGlobalStateForTest)

	var buf bytes.Buffer

	// 1. mkdisk valido captura salida en buffer
	if err := RunMkdisk(&buf, 2, "M", "FF"); err != nil {
		t.Fatalf("RunMkdisk valido fallo: %v", err)
	}
	if !strings.Contains(buf.String(), "Disco creado exitosamente") {
		t.Fatalf("salida de RunMkdisk no se escribio en io.Writer: %q", buf.String())
	}

	// 2. mkdisk invalido retorna error explicito
	buf.Reset()
	if err := RunMkdisk(&buf, 2, "X", "FF"); err == nil {
		t.Fatalf("se esperaba error con unidad invalida en RunMkdisk")
	}

	// 3. fdisk, mount, mkfs, login, mkgrp, mkusr, mkdir, mkfile, cat, rep escriben en io.Writer
	buf.Reset()
	if err := RunFdisk(&buf, 1, "M", "VDIC-A", "P", "FF", "Part1"); err != nil {
		t.Fatalf("RunFdisk fallo: %v", err)
	}
	if !strings.Contains(buf.String(), "Particion 'Part1'") {
		t.Fatalf("salida de RunFdisk inesperada: %q", buf.String())
	}

	buf.Reset()
	if err := RunMount(&buf, "VDIC-A", "Part1"); err != nil {
		t.Fatalf("RunMount fallo: %v", err)
	}
	if !strings.Contains(buf.String(), "271A") {
		t.Fatalf("salida de RunMount inesperada: %q", buf.String())
	}

	buf.Reset()
	if err := RunMounted(&buf); err != nil {
		t.Fatalf("RunMounted fallo: %v", err)
	}
	if !strings.Contains(buf.String(), "ID: 271A") {
		t.Fatalf("salida de RunMounted inesperada: %q", buf.String())
	}

	buf.Reset()
	if err := RunMkfs(&buf, "271A", "full"); err != nil {
		t.Fatalf("RunMkfs fallo: %v", err)
	}
	if !strings.Contains(buf.String(), "Sistema de archivos EXT2 creado exitosamente") {
		t.Fatalf("salida de RunMkfs inesperada: %q", buf.String())
	}

	buf.Reset()
	if err := RunLogin(&buf, "root", "123", "271A"); err != nil {
		t.Fatalf("RunLogin fallo: %v", err)
	}

	buf.Reset()
	if err := RunMkdir(&buf, "/docs", false); err != nil {
		t.Fatalf("RunMkdir fallo: %v", err)
	}

	buf.Reset()
	if err := RunMkfile(&buf, "/docs/info.txt", false, 12, "", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("RunMkfile fallo: %v", err)
	}

	buf.Reset()
	if err := RunCat(&buf, map[string]string{"file1": "/docs/info.txt"}); err != nil {
		t.Fatalf("RunCat fallo: %v", err)
	}
	if !strings.Contains(buf.String(), "012345678901") {
		t.Fatalf("RunCat no escribio el contenido en io.Writer: %q", buf.String())
	}

	// cat sobre archivo inexistente debe retornar error
	buf.Reset()
	if err := RunCat(&buf, map[string]string{"file1": "/docs/noexiste.txt"}); err == nil {
		t.Fatalf("RunCat debio retornar error para archivo inexistente")
	}

	// rep valido e invalido
	repPath := filepath.Join(t.TempDir(), "sb.html")
	buf.Reset()
	if err := RunRep(&buf, "sb", repPath, "271A", ""); err != nil {
		t.Fatalf("RunRep sb fallo: %v", err)
	}
	if !strings.Contains(buf.String(), "Reporte SUPERBLOCK generado") {
		t.Fatalf("RunRep no escribio en io.Writer: %q", buf.String())
	}

	buf.Reset()
	if err := RunRep(&buf, "invalido", repPath, "271A", ""); err == nil {
		t.Fatalf("RunRep debio retornar error para tipo de reporte invalido")
	}

	buf.Reset()
	if err := RunLogout(&buf); err != nil {
		t.Fatalf("RunLogout fallo: %v", err)
	}
}
