package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiskReportIncludesLogicalPartitionsAndEBRs(t *testing.T) {
	t.Chdir(t.TempDir())
	ResetRuntimeState()
	t.Cleanup(ResetRuntimeState)

	var buf bytes.Buffer
	if err := RunMkdisk(&buf, 5, "M", "FF"); err != nil {
		t.Fatalf("mkdisk fallo: %v", err)
	}
	if err := RunFdisk(&buf, 1, "M", "VDIC-A", "P", "FF", "Prim1"); err != nil {
		t.Fatalf("fdisk primaria fallo: %v", err)
	}
	if err := RunFdisk(&buf, 2, "M", "VDIC-A", "E", "FF", "Ext1"); err != nil {
		t.Fatalf("fdisk extendida fallo: %v", err)
	}
	if err := RunFdisk(&buf, 512, "K", "VDIC-A", "L", "FF", "LogicaAlpha"); err != nil {
		t.Fatalf("fdisk logica 1 fallo: %v", err)
	}
	if err := RunFdisk(&buf, 256, "K", "VDIC-A", "L", "FF", "LogicaBeta"); err != nil {
		t.Fatalf("fdisk logica 2 fallo: %v", err)
	}
	if err := RunMount(&buf, "VDIC-A", "Prim1"); err != nil {
		t.Fatalf("mount fallo: %v", err)
	}

	if err := RunRep(&buf, "disk", "disk_logicas.html", "271A", ""); err != nil {
		t.Fatalf("rep disk fallo: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(ReportsDirectory, "disk_logicas.html"))
	if err != nil {
		t.Fatalf("no se pudo leer disk_logicas.html: %v", err)
	}
	html := string(raw)

	expectedSnippets := []string{
		"segment-primary",
		"segment-logical",
		"Prim1",
		"LogicaAlpha",
		"LogicaBeta",
		"EBR",
		"Total verificado: <strong>100.0%</strong>",
	}
	for _, snippet := range expectedSnippets {
		if !strings.Contains(html, snippet) {
			t.Errorf("disk_logicas.html no contiene %q", snippet)
		}
	}
}

func TestFileReportReturnsErrorWhenTargetDoesNotExistAndDoesNotCreateFile(t *testing.T) {
	t.Chdir(t.TempDir())
	ResetRuntimeState()
	t.Cleanup(ResetRuntimeState)

	var buf bytes.Buffer
	if err := RunMkdisk(&buf, 2, "M", "FF"); err != nil {
		t.Fatalf("mkdisk fallo: %v", err)
	}
	if err := RunFdisk(&buf, 1, "M", "VDIC-A", "P", "FF", "Part1"); err != nil {
		t.Fatalf("fdisk fallo: %v", err)
	}
	if err := RunMount(&buf, "VDIC-A", "Part1"); err != nil {
		t.Fatalf("mount fallo: %v", err)
	}
	if err := RunMkfs(&buf, "271A", "full"); err != nil {
		t.Fatalf("mkfs fallo: %v", err)
	}
	if err := RunLogin(&buf, "root", "123", "271A"); err != nil {
		t.Fatalf("login fallo: %v", err)
	}
	if err := RunMkdir(&buf, "/docs", false); err != nil {
		t.Fatalf("mkdir fallo: %v", err)
	}
	if err := RunMkfile(&buf, "/docs/ok.txt", false, 15, "", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("mkfile fallo: %v", err)
	}

	// archivo inexistente debe devolver error real y no crear el reporte en disco
	missingErr := RunRep(&buf, "file", "faltante.txt", "271A", "/docs/no_existe.txt")
	if missingErr == nil {
		t.Fatalf("se esperaba error al generar reporte file sobre un archivo inexistente")
	}
	if _, statErr := os.Stat(filepath.Join(ReportsDirectory, "faltante.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("no debio crearse faltante.txt cuando el archivo solicitado no existe")
	}

	// un directorio tampoco debe aceptarse como archivo en rep -name=file
	dirErr := RunRep(&buf, "file", "carpeta.txt", "271A", "/docs")
	if dirErr == nil {
		t.Fatalf("se esperaba error al generar reporte file sobre un directorio")
	}
	if _, statErr := os.Stat(filepath.Join(ReportsDirectory, "carpeta.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("no debio crearse carpeta.txt cuando la ruta apunta a un directorio")
	}

	// archivo valido si debe generarse correctamente con su contenido
	if err := RunRep(&buf, "file", "valido.txt", "271A", "/docs/ok.txt"); err != nil {
		t.Fatalf("rep file sobre archivo existente fallo: %v", err)
	}
	content, err := os.ReadFile(filepath.Join(ReportsDirectory, "valido.txt"))
	if err != nil {
		t.Fatalf("no se pudo leer valido.txt: %v", err)
	}
	if !strings.Contains(string(content), "012345678901234") {
		t.Fatalf("valido.txt no contiene el contenido esperado:\n%s", string(content))
	}
}
