package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAllDemoScriptsExecuteCleanlyAndPreserveExistingSessionResources(t *testing.T) {
	baseDir := t.TempDir()
	wm, err := NewWorkspaceManager(WorkspaceManagerConfig{
		BaseDir:            baseDir,
		MaxActiveSessions:  10,
		MaxDisksPerSession: 5,
		MaxStorageBytes:    50 * 1024 * 1024,
		SessionTTL:         10 * time.Minute,
	})
	if err != nil {
		t.Fatalf("error creando WorkspaceManager: %v", err)
	}
	t.Cleanup(wm.CloseAll)

	mux := newHTTPMuxWithManager(wm)

	// 1. Crear una sesion previa con recursos propios en VDIC-A y 271A
	existingSID := createTestSessionOnMux(t, mux)
	existingSetup := []string{
		"mkdisk -size=2 -unit=M -fit=FF",
		"fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=Trabajo",
		"mount -diskName=VDIC-A -name=Trabajo",
		"mkfs -id=271A -type=full",
		"login -user=root -pass=123 -id=271A",
		"mkfile -path=/propio.txt -size=35",
		"rep -id=271A -path=mi_reporte.html -name=sb",
	}
	for _, cmd := range existingSetup {
		if resp := execHTTPCommandInSession(t, mux, existingSID, cmd); !resp.Success {
			t.Fatalf("fallo preparando sesion existente en %q: %+v", cmd, resp)
		}
	}

	// 2. Ejecutar cada script real de examples/ en una nueva sesion independiente sin borrar la anterior
	demoSpecs := []struct {
		file            string
		expectedDisks   int
		expectedParts   int
		expectedMounted int
		expectedReports int
	}{
		{"basic-demo.smia", 1, 1, 1, 0},
		{"partitions-demo.smia", 1, 6, 2, 2},
		{"reports-demo.smia", 1, 3, 1, 6},
	}

	for _, spec := range demoSpecs {
		scriptPath := filepath.Join("..", "examples", spec.file)
		rawBytes, readErr := os.ReadFile(scriptPath)
		if readErr != nil {
			t.Fatalf("no se pudo leer script de demostracion %s: %v", scriptPath, readErr)
		}

		demoSID := createTestSessionOnMux(t, mux)
		if demoSID == existingSID {
			t.Fatalf("la nueva sesion de demostracion no debe reutilizar el ID existente")
		}

		lines := strings.Split(strings.ReplaceAll(string(rawBytes), "\r\n", "\n"), "\n")
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			resp := execHTTPCommandInSession(t, mux, demoSID, trimmed)
			if !resp.Success {
				t.Fatalf("script %s fallo en comando %q: %+v", spec.file, trimmed, resp)
			}
		}

		disksResp, _ := listDisksInSession(t, mux, demoSID)
		if len(disksResp.Disks) != spec.expectedDisks {
			t.Fatalf("%s: esperados %d disco(s), obtenidos %d", spec.file, spec.expectedDisks, len(disksResp.Disks))
		}
		totalParts := 0
		totalMounted := 0
		for _, d := range disksResp.Disks {
			totalMounted += d.MountedCount
			for _, p := range d.Partitions {
				totalParts++
				totalParts += len(p.Logical)
			}
		}
		if totalParts != spec.expectedParts || totalMounted != spec.expectedMounted {
			t.Fatalf("%s: esperadas %d particiones y %d montadas, obtenido %d particiones y %d montadas",
				spec.file, spec.expectedParts, spec.expectedMounted, totalParts, totalMounted)
		}

		reportsResp := listReportsInSession(t, mux, demoSID)
		if len(reportsResp.Reports) != spec.expectedReports {
			t.Fatalf("%s: esperados %d reportes, obtenidos %d", spec.file, spec.expectedReports, len(reportsResp.Reports))
		}
	}

	// 3. Verificar que la sesion original sigue intacta y sin alteraciones tras ejecutar los tres ejemplos
	existingDisks, _ := listDisksInSession(t, mux, existingSID)
	if len(existingDisks.Disks) != 1 || existingDisks.Disks[0].Partitions[0].Name != "Trabajo" || !existingDisks.Disks[0].Partitions[0].Mounted {
		t.Fatalf("la sesion original fue alterada tras ejecutar demostraciones: %+v", existingDisks.Disks)
	}

	catResp := execHTTPCommandInSession(t, mux, existingSID, "cat -file1=/propio.txt")
	if !catResp.Success || !strings.Contains(catResp.Output, "01234567890123456789012345678901234") {
		t.Fatalf("el archivo /propio.txt de la sesion original no se conservo intacto: %+v", catResp)
	}

	existingReports := listReportsInSession(t, mux, existingSID)
	if len(existingReports.Reports) != 1 || existingReports.Reports[0].Name != "mi_reporte.html" {
		t.Fatalf("los reportes de la sesion original fueron modificados: %+v", existingReports.Reports)
	}
}
