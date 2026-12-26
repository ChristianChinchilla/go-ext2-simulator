package main

import (
	"backend/commands"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func listReportsInSession(t *testing.T, mux *http.ServeMux, sessionID string) ReportsListResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/reports", nil)
	if sessionID != "" {
		req.Header.Set(headerSessionID, sessionID)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperado HTTP 200 en GET /reports, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	var resp ReportsListResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("error decodificando GET /reports: %v", err)
	}
	return resp
}

func TestHTTPReportsListViewDownloadAndCrossSessionIsolation(t *testing.T) {
	baseDir := t.TempDir()
	wm, err := NewWorkspaceManager(WorkspaceManagerConfig{
		BaseDir:            baseDir,
		MaxActiveSessions:  10,
		MaxDisksPerSession: 5,
		MaxStorageBytes:    20 * 1024 * 1024,
		SessionTTL:         10 * time.Minute,
	})
	if err != nil {
		t.Fatalf("error creando WorkspaceManager: %v", err)
	}
	t.Cleanup(wm.CloseAll)

	mux := newHTTPMuxWithManager(wm)
	sidA := createTestSessionOnMux(t, mux)
	sidB := createTestSessionOnMux(t, mux)

	// listado inicial vacio
	initialA := listReportsInSession(t, mux, sidA)
	if !initialA.Success || len(initialA.Reports) != 0 {
		t.Fatalf("esperado listado inicial vacio para sesion A, obtenido: %+v", initialA)
	}

	// preparar disco con particiones primaria, extendida, logicas, archivo y reportes HTML/TXT en sesion A
	setupA := []string{
		"mkdisk -size=5 -unit=M -fit=FF",
		"fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=Prim1",
		"fdisk -size=2 -unit=M -diskName=VDIC-A -type=E -fit=FF -name=Ext1",
		"fdisk -size=512 -unit=K -diskName=VDIC-A -type=L -fit=FF -name=LogA",
		"mount -diskName=VDIC-A -name=Prim1",
		"mkfs -id=271A -type=full",
		"login -user=root -pass=123 -id=271A",
		"mkfile -path=/hola.txt -size=12",
		"rep -id=271A -path=disk.html -name=disk",
		"rep -id=271A -path=nota.txt -name=file -path_file_ls=/hola.txt",
	}
	for _, cmd := range setupA {
		if resp := execHTTPCommandInSession(t, mux, sidA, cmd); !resp.Success {
			t.Fatalf("sesion A fallo en %q: %+v", cmd, resp)
		}
	}

	// un reporte file sobre archivo inexistente no debe registrarse ni crearse
	badFileRep := execHTTPCommandInSession(t, mux, sidA, "rep -id=271A -path=invalido.txt -name=file -path_file_ls=/noexiste.txt")
	if badFileRep.Success {
		t.Fatalf("rep file sobre archivo inexistente debio fallar: %+v", badFileRep)
	}

	listA := listReportsInSession(t, mux, sidA)
	if !listA.Success || len(listA.Reports) != 2 {
		t.Fatalf("esperados 2 reportes en sesion A, obtenidos: %+v", listA)
	}

	var diskRec, fileRec *commands.ReportRecord
	for i := range listA.Reports {
		rec := listA.Reports[i]
		if !commands.IsValidReportID(rec.ID) {
			t.Fatalf("el ID del reporte no cumple formato opaco seguro: %q", rec.ID)
		}
		if strings.Contains(rec.DisplayPath, baseDir) || strings.Contains(rec.DisplayPath, sidA) {
			t.Fatalf("fuga de ruta interna del servidor en DisplayPath: %q", rec.DisplayPath)
		}
		switch rec.Type {
		case "disk":
			diskRec = &listA.Reports[i]
		case "file":
			fileRec = &listA.Reports[i]
		}
	}
	if diskRec == nil || fileRec == nil {
		t.Fatalf("faltan tipos de reporte esperados (disk y file): %+v", listA.Reports)
	}
	if diskRec.Format != "html" || fileRec.Format != "txt" {
		t.Fatalf("formatos inesperados: disk=%q file=%q", diskRec.Format, fileRec.Format)
	}

	// consultar reporte HTML en sesion A
	viewDiskReq := httptest.NewRequest(http.MethodGet, "/reports/"+diskRec.ID, nil)
	viewDiskReq.Header.Set(headerSessionID, sidA)
	viewDiskRec := httptest.NewRecorder()
	mux.ServeHTTP(viewDiskRec, viewDiskReq)
	if viewDiskRec.Code != http.StatusOK {
		t.Fatalf("esperado HTTP 200 consultando disk.html, obtenido %d", viewDiskRec.Code)
	}
	if ct := viewDiskRec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type inesperado para reporte HTML: %q", ct)
	}
	if csp := viewDiskRec.Header().Get("Content-Security-Policy"); csp != "sandbox" {
		t.Fatalf("Content-Security-Policy sandbox esperado, obtenido %q", csp)
	}
	if !strings.Contains(viewDiskRec.Body.String(), "LogA") || !strings.Contains(viewDiskRec.Body.String(), "segment-logical") {
		t.Fatalf("disk.html consultado no incluye la particion logica LogA")
	}

	// descargar reporte TXT en sesion A
	dlFileReq := httptest.NewRequest(http.MethodGet, "/reports/"+fileRec.ID+"/download", nil)
	dlFileReq.Header.Set(headerSessionID, sidA)
	dlFileRec := httptest.NewRecorder()
	mux.ServeHTTP(dlFileRec, dlFileReq)
	if dlFileRec.Code != http.StatusOK {
		t.Fatalf("esperado HTTP 200 descargando nota.txt, obtenido %d", dlFileRec.Code)
	}
	if cd := dlFileRec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment;") || !strings.Contains(cd, "nota.txt") {
		t.Fatalf("Content-Disposition inesperado en descarga: %q", cd)
	}
	if !strings.Contains(dlFileRec.Body.String(), "012345678901") {
		t.Fatalf("contenido descargado de nota.txt incompleto: %q", dlFileRec.Body.String())
	}

	// sesion B no debe ver ni poder consultar o descargar reportes de sesion A
	listB := listReportsInSession(t, mux, sidB)
	if !listB.Success || len(listB.Reports) != 0 {
		t.Fatalf("sesion B no debe ver reportes de sesion A: %+v", listB)
	}

	for _, urlPath := range []string{"/reports/" + diskRec.ID, "/reports/" + diskRec.ID + "/download"} {
		crossReq := httptest.NewRequest(http.MethodGet, urlPath, nil)
		crossReq.Header.Set(headerSessionID, sidB)
		crossRec := httptest.NewRecorder()
		mux.ServeHTTP(crossRec, crossReq)
		if crossRec.Code != http.StatusNotFound {
			t.Fatalf("sesion B debio recibir HTTP 404 al acceder a %s de sesion A, obtenido %d", urlPath, crossRec.Code)
		}
	}

	// validar rechazo de autenticacion faltante/invalida y de rutas arbitrarias en lugar de IDs opacos
	unauthPaths := []string{"/reports", "/reports/" + diskRec.ID, "/reports/" + diskRec.ID + "/download"}
	for _, urlPath := range unauthPaths {
		req := httptest.NewRequest(http.MethodGet, urlPath, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("esperado HTTP 401 sin X-Session-ID en %s, obtenido %d", urlPath, rec.Code)
		}
	}

	badIDPaths := []string{
		"/reports/disk.html",
		"/reports/..%2F..%2Fetc%2Fpasswd",
		"/reports/not-a-valid-id/download",
		"/reports/" + diskRec.ID + "/extra/path",
	}
	for _, urlPath := range badIDPaths {
		req := httptest.NewRequest(http.MethodGet, urlPath, nil)
		req.Header.Set(headerSessionID, sidA)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("esperado HTTP 400 para ruta/ID invalido %s, obtenido %d", urlPath, rec.Code)
		}
	}
}
