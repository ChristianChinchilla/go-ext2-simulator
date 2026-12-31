package main

import (
	"backend/commands"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func createTestSessionOnMux(t *testing.T, mux *http.ServeMux) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/session", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("esperado HTTP 201 creando sesion, obtenido %d: %s", rec.Code, rec.Body.String())
	}
	var sResp SessionResponse
	if err := json.NewDecoder(rec.Body).Decode(&sResp); err != nil || !sResp.Success || sResp.SessionID == "" {
		t.Fatalf("respuesta invalida de POST /session: %+v err=%v", sResp, err)
	}
	return sResp.SessionID
}

func newTestHTTPMuxAndSession(t *testing.T) (*http.ServeMux, string) {
	t.Helper()
	mux := newHTTPMux()
	sessionID := createTestSessionOnMux(t, mux)
	return mux, sessionID
}

func execHTTPCommandInSession(t *testing.T, mux *http.ServeMux, sessionID string, cmd string) CommandResponse {
	t.Helper()

	payload, err := json.Marshal(CommandRequest{Command: cmd})
	if err != nil {
		t.Fatalf("error serializando comando: %v", err)
	}

	done := make(chan CommandResponse, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/execute", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(headerSessionID, sessionID)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		var resp CommandResponse
		if decErr := json.NewDecoder(rec.Body).Decode(&resp); decErr != nil {
			t.Errorf("error decodificando respuesta HTTP para %q: %v", cmd, decErr)
		}
		done <- resp
	}()

	select {
	case resp := <-done:
		return resp
	case <-time.After(3 * time.Second):
		t.Fatalf("la peticion HTTP para %q se bloqueo mas de 3 segundos", cmd)
		return CommandResponse{}
	}
}

func TestHTTPMkfileOverwriteDoesNotBlock(t *testing.T) {
	t.Chdir(t.TempDir())
	commands.ResetRuntimeState()
	t.Cleanup(commands.ResetRuntimeState)

	mux, sid := newTestHTTPMuxAndSession(t)

	execHTTPCommandInSession(t, mux, sid, "mkdisk -size=5 -unit=M -fit=FF")
	execHTTPCommandInSession(t, mux, sid, "fdisk -size=2 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=Part1")
	execHTTPCommandInSession(t, mux, sid, "mount -diskName=VDIC-A -name=Part1")
	execHTTPCommandInSession(t, mux, sid, "mkfs -id=271A -type=full")
	execHTTPCommandInSession(t, mux, sid, "login -user=root -pass=123 -id=271A")

	createResp := execHTTPCommandInSession(t, mux, sid, "mkfile -path=/reporte.txt -size=10")
	if !createResp.Success {
		t.Fatalf("fallo la creacion inicial: error=%q output=%q", createResp.Error, createResp.Output)
	}

	// sin confirmacion explicita debe terminar de inmediato rechazando la sobrescritura
	rejectResp := execHTTPCommandInSession(t, mux, sid, "mkfile -path=/reporte.txt -size=16")
	if rejectResp.Success {
		t.Fatalf("se esperaba rechazo al sobrescribir sin -f/-overwrite")
	}
	if !strings.Contains(rejectResp.Error, "-f") {
		t.Fatalf("mensaje de error inesperado: %q", rejectResp.Error)
	}

	// con -overwrite debe sobrescribir sin bloquear
	forceResp := execHTTPCommandInSession(t, mux, sid, "mkfile -path=/reporte.txt -size=16 -overwrite")
	if !forceResp.Success {
		t.Fatalf("fallo la sobrescritura confirmada con -overwrite: error=%q output=%q", forceResp.Error, forceResp.Output)
	}

	catResp := execHTTPCommandInSession(t, mux, sid, "cat -file1=/reporte.txt")
	if !catResp.Success || !strings.Contains(catResp.Output, "0123456789012345") {
		t.Fatalf("cat no devolvio el nuevo contenido tras sobrescribir: success=%v output=%q err=%q", catResp.Success, catResp.Output, catResp.Error)
	}
}

func TestHTTPExecuteErrorResponsesForAllCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	commands.ResetRuntimeState()
	t.Cleanup(commands.ResetRuntimeState)

	mux, sid := newTestHTTPMuxAndSession(t)

	// metodo HTTP invalido (GET -> 405 JSON)
	getReq := httptest.NewRequest(http.MethodGet, "/execute", nil)
	getRec := httptest.NewRecorder()
	mux.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("esperado HTTP 405 para GET /execute, obtenido %d", getRec.Code)
	}
	var getResp CommandResponse
	if err := json.NewDecoder(getRec.Body).Decode(&getResp); err != nil || getResp.Success || getResp.Error == "" {
		t.Fatalf("respuesta JSON invalida para 405: %+v err=%v", getResp, err)
	}

	// JSON mal formado con sesion valida (400 JSON)
	badReq := httptest.NewRequest(http.MethodPost, "/execute", strings.NewReader("{bad json"))
	badReq.Header.Set(headerSessionID, sid)
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("esperado HTTP 400 para JSON invalido, obtenido %d", badRec.Code)
	}

	// errores de negocio antes de crear disco/sesion
	repPath := "out.html"
	failingBeforeSetup := []string{
		"",
		"   ",
		"comando_desconocido",
		"mkdisk -size=-5",
		"mkdisk -size=2 -unit=X",
		"rmdisk -diskName=NO_EXISTE",
		"fdisk -size=1 -unit=M -diskName=NO_EXISTE -type=P -name=P1",
		"mount -diskName=NO_EXISTE -name=P1",
		"mkfs -id=999Z -type=full",
		"login -user=root -pass=123 -id=999Z",
		"logout",
		"mkgrp -name=devs",
		"mkusr -user=alice -pass=123 -grp=devs",
		"mkdir -path=/docs",
		"mkfile -path=/a.txt -size=5",
		"cat -file1=/a.txt",
		"rep -id=999Z -path=" + repPath + " -name=sb",
	}

	for _, cmd := range failingBeforeSetup {
		resp := execHTTPCommandInSession(t, mux, sid, cmd)
		if resp.Success {
			t.Errorf("el comando fallido %q devolvio success=true (output=%q)", cmd, resp.Output)
		}
		if strings.TrimSpace(resp.Error) == "" {
			t.Errorf("el comando fallido %q no incluyo mensaje en Error", cmd)
		}
	}

	// preparar entorno valido y probar errores de negocio con disco y sesion activa
	if r := execHTTPCommandInSession(t, mux, sid, "mkdisk -size=2 -unit=M -fit=FF"); !r.Success {
		t.Fatalf("setup mkdisk fallo: %+v", r)
	}
	if r := execHTTPCommandInSession(t, mux, sid, "fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -name=P1"); !r.Success {
		t.Fatalf("setup fdisk fallo: %+v", r)
	}
	if r := execHTTPCommandInSession(t, mux, sid, "mount -diskName=VDIC-A -name=P1"); !r.Success {
		t.Fatalf("setup mount fallo: %+v", r)
	}
	if r := execHTTPCommandInSession(t, mux, sid, "mkfs -id=271A -type=full"); !r.Success {
		t.Fatalf("setup mkfs fallo: %+v", r)
	}

	// errores con disco montado y formateado
	failingAfterSetup := []string{
		"rmdisk -diskName=VDIC-A",
		"mkfs -id=271A -type=fast",
		"login -user=root -pass=wrong -id=271A",
		"rep -id=271A -path=" + repPath + " -name=desconocido",
		"rep -id=271A -path=" + repPath + " -name=file",
	}
	for _, cmd := range failingAfterSetup {
		resp := execHTTPCommandInSession(t, mux, sid, cmd)
		if resp.Success || strings.TrimSpace(resp.Error) == "" {
			t.Errorf("esperado success=false con error para %q, obtenido: %+v", cmd, resp)
		}
	}

	// iniciar sesion con root y validar errores de archivos/usuarios/permisos
	if r := execHTTPCommandInSession(t, mux, sid, "login -user=root -pass=123 -id=271A"); !r.Success {
		t.Fatalf("setup login fallo: %+v", r)
	}
	failingWithSession := []string{
		"mkusr -user=alice -pass=123 -grp=inexistente",
		"mkdir -path=/noexiste/sub",
		"mkfile -path=/grande.txt -size=1000",
		"cat -file1=/inexistente.txt",
	}
	for _, cmd := range failingWithSession {
		resp := execHTTPCommandInSession(t, mux, sid, cmd)
		if resp.Success || strings.TrimSpace(resp.Error) == "" {
			t.Errorf("esperado success=false con error para %q, obtenido: %+v", cmd, resp)
		}
	}
}

func TestHTTPExecuteHandlesCommentsAndInlineComments(t *testing.T) {
	t.Chdir(t.TempDir())
	commands.ResetRuntimeState()
	t.Cleanup(commands.ResetRuntimeState)

	mux, sid := newTestHTTPMuxAndSession(t)

	commentResp := execHTTPCommandInSession(t, mux, sid, "# solo un comentario")
	if !commentResp.Success {
		t.Fatalf("un comentario puro no debe fallar: %+v", commentResp)
	}

	inlineResp := execHTTPCommandInSession(t, mux, sid, "mkdisk -size=1 -unit=M -fit=FF # comentario inline")
	if !inlineResp.Success {
		t.Fatalf("un comando con comentario inline debe ejecutarse correctamente: %+v", inlineResp)
	}
}

func createSessionOverNetwork(t *testing.T, client *http.Client, baseURL string) string {
	t.Helper()
	resp, err := client.Post(baseURL+"/session", "application/json", nil)
	if err != nil {
		t.Fatalf("error llamando POST /session: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("esperado HTTP 201 en POST /session, obtenido %d", resp.StatusCode)
	}
	var out SessionResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || !out.Success || out.SessionID == "" {
		t.Fatalf("respuesta invalida de POST /session: %+v err=%v", out, err)
	}
	return out.SessionID
}

func postExecuteOverNetwork(client *http.Client, baseURL, sessionID, cmd string) (CommandResponse, error) {
	payload, err := json.Marshal(CommandRequest{Command: cmd})
	if err != nil {
		return CommandResponse{}, err
	}
	req, err := http.NewRequest(http.MethodPost, baseURL+"/execute", bytes.NewReader(payload))
	if err != nil {
		return CommandResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if sessionID != "" {
		req.Header.Set(headerSessionID, sessionID)
	}
	resp, err := client.Do(req)
	if err != nil {
		return CommandResponse{}, err
	}
	defer resp.Body.Close()

	var out CommandResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return CommandResponse{}, err
	}
	return out, nil
}

func TestHTTPConcurrentMountsAndOutputIsolation(t *testing.T) {
	t.Chdir(t.TempDir())
	commands.ResetRuntimeState()
	t.Cleanup(commands.ResetRuntimeState)

	server := httptest.NewServer(newHTTPMux())
	defer server.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	sid := createSessionOverNetwork(t, client, server.URL)

	// preparar disco con 4 particiones primarias
	setupCmds := []string{
		"mkdisk -size=5 -unit=M -fit=FF",
		"fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=P1",
		"fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=P2",
		"fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=P3",
		"fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=P4",
	}
	for _, cmd := range setupCmds {
		resp, err := postExecuteOverNetwork(client, server.URL, sid, cmd)
		if err != nil || !resp.Success {
			t.Fatalf("setup %q fallo: err=%v resp=%+v", cmd, err, resp)
		}
	}

	// lanzar montajes concurrentes duplicados + consultas + comandos invalidos en paralelo
	type mountOutcome struct {
		part string
		resp CommandResponse
		err  error
	}

	partitions := []string{"P1", "P2", "P3", "P4"}
	mountResults := make(chan mountOutcome, len(partitions)*2)
	invalidResults := make(chan CommandResponse, 4)
	var wg sync.WaitGroup

	for _, part := range partitions {
		for attempt := 0; attempt < 2; attempt++ {
			wg.Add(1)
			go func(p string) {
				defer wg.Done()
				resp, err := postExecuteOverNetwork(client, server.URL, sid, fmt.Sprintf("mount -diskName=VDIC-A -name=%s", p))
				mountResults <- mountOutcome{part: p, resp: resp, err: err}
			}(part)
		}
	}

	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := postExecuteOverNetwork(client, server.URL, sid, "mkdisk -size=-1")
			if err != nil {
				t.Errorf("error de red en mkdisk invalido concurrente: %v", err)
				return
			}
			invalidResults <- resp
		}()
	}

	wg.Wait()
	close(mountResults)
	close(invalidResults)

	successByPart := make(map[string]int)
	rejectedByPart := make(map[string]int)
	for res := range mountResults {
		if res.err != nil {
			t.Fatalf("error HTTP en mount concurrente (%s): %v", res.part, res.err)
		}
		if res.resp.Success {
			successByPart[res.part]++
		} else {
			rejectedByPart[res.part]++
		}
	}

	for _, part := range partitions {
		if successByPart[part] != 1 || rejectedByPart[part] != 1 {
			t.Fatalf("particion %s: esperado 1 exito y 1 rechazo, obtenido exito=%d rechazo=%d",
				part, successByPart[part], rejectedByPart[part])
		}
	}

	// verificar que ninguna respuesta de error mezclo salida de mount
	for resp := range invalidResults {
		if resp.Success {
			t.Fatalf("mkdisk -size=-1 debio fallar en concurrencia")
		}
		if strings.Contains(resp.Output, "Particion") || strings.Contains(resp.Output, "27") {
			t.Fatalf("fuga/mezcla de salida detectada en respuesta concurrente: %+v", resp)
		}
	}

	// verificar que mounted contiene exactamente los 4 IDs unicos esperados
	mountedResp, err := postExecuteOverNetwork(client, server.URL, sid, "mounted")
	if err != nil || !mountedResp.Success {
		t.Fatalf("mounted fallo tras concurrencia: err=%v resp=%+v", err, mountedResp)
	}
	for _, expectedID := range []string{"271A", "272A", "273A", "274A"} {
		if !strings.Contains(mountedResp.Output, "ID: "+expectedID) {
			t.Fatalf("falta identificador %s en mounted tras ejecucion concurrente:\n%s", expectedID, mountedResp.Output)
		}
	}
}

func TestHTTPConcurrentFileCreationsMaintainConsistency(t *testing.T) {
	t.Chdir(t.TempDir())
	commands.ResetRuntimeState()
	t.Cleanup(commands.ResetRuntimeState)

	server := httptest.NewServer(newHTTPMux())
	defer server.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	sid := createSessionOverNetwork(t, client, server.URL)

	setupCmds := []string{
		"mkdisk -size=5 -unit=M -fit=FF",
		"fdisk -size=2 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=P1",
		"mount -diskName=VDIC-A -name=P1",
		"mkfs -id=271A -type=full",
		"login -user=root -pass=123 -id=271A",
	}
	for _, cmd := range setupCmds {
		resp, err := postExecuteOverNetwork(client, server.URL, sid, cmd)
		if err != nil || !resp.Success {
			t.Fatalf("setup %q fallo: err=%v resp=%+v", cmd, err, resp)
		}
	}

	const totalFiles = 10
	var wg sync.WaitGroup
	errCh := make(chan string, totalFiles*2)

	for i := 0; i < totalFiles; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			size := 10 + idx*5
			filePath := fmt.Sprintf("/f%d.txt", idx)

			createResp, err := postExecuteOverNetwork(client, server.URL, sid, fmt.Sprintf("mkfile -path=%s -size=%d", filePath, size))
			if err != nil || !createResp.Success {
				errCh <- fmt.Sprintf("mkfile %s fallo: err=%v resp=%+v", filePath, err, createResp)
				return
			}

			catResp, err := postExecuteOverNetwork(client, server.URL, sid, fmt.Sprintf("cat -file1=%s", filePath))
			if err != nil || !catResp.Success {
				errCh <- fmt.Sprintf("cat %s fallo: err=%v resp=%+v", filePath, err, catResp)
				return
			}

			var expected strings.Builder
			for k := 0; k < size; k++ {
				expected.WriteByte(byte('0' + (k % 10)))
			}
			if !strings.Contains(catResp.Output, expected.String()) {
				errCh <- fmt.Sprintf("contenido inconsistente en %s: salida=%q", filePath, catResp.Output)
			}
		}(i)
	}

	wg.Wait()
	close(errCh)

	for msg := range errCh {
		t.Fatal(msg)
	}
}

func TestHTTPCORSDefaultLocalhostAndRejectsUntrustedOrigin(t *testing.T) {
	t.Setenv(envAllowedOrigins, "")
	mux := newHTTPMux()

	// preflight permitido desde localhost predeterminado
	optReq := httptest.NewRequest(http.MethodOptions, "/execute", nil)
	optReq.Header.Set("Origin", "http://localhost:5173")
	optRec := httptest.NewRecorder()
	mux.ServeHTTP(optRec, optReq)

	if optRec.Code != http.StatusOK {
		t.Fatalf("esperado HTTP 200 para OPTIONS desde localhost:5173, obtenido %d", optRec.Code)
	}
	if got := optRec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Access-Control-Allow-Origin inesperado: %q", got)
	}
	if got := optRec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("cabecera X-Content-Type-Options faltante o inesperada: %q", got)
	}
	if got := optRec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("cabecera X-Frame-Options faltante o inesperada: %q", got)
	}

	// GET /health permitido desde 127.0.0.1:5173
	healthReq := httptest.NewRequest(http.MethodGet, "/health", nil)
	healthReq.Header.Set("Origin", "http://127.0.0.1:5173")
	healthRec := httptest.NewRecorder()
	mux.ServeHTTP(healthRec, healthReq)
	if healthRec.Code != http.StatusOK {
		t.Fatalf("esperado HTTP 200 para GET /health desde 127.0.0.1:5173, obtenido %d", healthRec.Code)
	}
	if got := healthRec.Header().Get("Access-Control-Allow-Origin"); got != "http://127.0.0.1:5173" {
		t.Fatalf("Access-Control-Allow-Origin inesperado en /health: %q", got)
	}

	// origen externo no autorizado bloqueado en OPTIONS y POST
	for _, method := range []string{http.MethodOptions, http.MethodPost} {
		req := httptest.NewRequest(method, "/execute", strings.NewReader(`{"command":"mounted"}`))
		req.Header.Set("Origin", "https://evil.example")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("esperado HTTP 403 para %s desde origen no autorizado, obtenido %d", method, rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("no debe devolverse Access-Control-Allow-Origin para origen rechazado, obtenido %q", got)
		}
		var resp CommandResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil || resp.Success || resp.Error == "" {
			t.Fatalf("respuesta JSON invalida para rechazo CORS: %+v err=%v", resp, err)
		}
	}
}

func TestHTTPCORSCustomEnvOriginsAndWildcardRejected(t *testing.T) {
	t.Setenv(envAllowedOrigins, " https://app.extreamfs.dev/ , *, http://localhost:8088 ")
	mux := newHTTPMux()

	allowedOrigins := []string{"https://app.extreamfs.dev", "http://localhost:8088"}
	for _, origin := range allowedOrigins {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("origen configurado %q debio ser permitido, obtenido HTTP %d", origin, rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != origin {
			t.Fatalf("Access-Control-Allow-Origin esperado %q, obtenido %q", origin, got)
		}
	}

	disallowedOrigins := []string{"http://localhost:5173", "https://evil.example"}
	for _, origin := range disallowedOrigins {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("origen no incluido %q debio ser rechazado con 403, obtenido %d", origin, rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("wildcard o cabecera CORS no debe emitirse para %q: %q", origin, got)
		}
	}
}

func TestHTTPRequestBodySizeLimitReturns413(t *testing.T) {
	t.Chdir(t.TempDir())
	commands.ResetRuntimeState()
	t.Cleanup(commands.ResetRuntimeState)
	t.Setenv(envMaxRequestBodyBytes, "")

	mux, sid := newTestHTTPMuxAndSession(t)

	// payload mayor al limite predeterminado de 64 KB
	oversizedCmd := strings.Repeat("a", int(defaultMaxRequestBodyBytes)+1024)
	payload, _ := json.Marshal(CommandRequest{Command: oversizedCmd})

	req := httptest.NewRequest(http.MethodPost, "/execute", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(headerSessionID, sid)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("esperado HTTP 413 para peticion sobredimensionada, obtenido %d", rec.Code)
	}
	var resp CommandResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil || resp.Success || resp.Error == "" {
		t.Fatalf("respuesta JSON invalida para 413: %+v err=%v", resp, err)
	}

	// verificar limite personalizado mediante variable de entorno
	t.Setenv(envMaxRequestBodyBytes, "128")
	mediumPayload, _ := json.Marshal(CommandRequest{Command: strings.Repeat("x", 200)})
	req2 := httptest.NewRequest(http.MethodPost, "/execute", bytes.NewReader(mediumPayload))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set(headerSessionID, sid)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("esperado HTTP 413 con MAX_REQUEST_BODY_BYTES=128, obtenido %d", rec2.Code)
	}
}

func TestHTTPResponsesDoNotExposeInternalPathsOrPasswords(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)
	commands.ResetRuntimeState()
	t.Cleanup(commands.ResetRuntimeState)

	mux, sid := newTestHTTPMuxAndSession(t)

	workDirSlash := filepath.ToSlash(workDir)
	assertNoInternalPath := func(label string, resp CommandResponse) {
		t.Helper()
		combined := resp.Output + "\n" + resp.Error
		if strings.Contains(combined, workDir) || strings.Contains(combined, workDirSlash) || strings.Contains(combined, sid) {
			t.Fatalf("fuga de ruta interna o workspace en %s: %+v", label, resp)
		}
	}

	steps := []struct {
		label string
		cmd   string
	}{
		{"mkdisk", "mkdisk -size=2 -unit=M -fit=FF"},
		{"fdisk", "fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=P1"},
		{"mount", "mount -diskName=VDIC-A -name=P1"},
		{"mounted", "mounted"},
		{"mkfs", "mkfs -id=271A -type=full"},
		{"login_root", "login -user=root -pass=123 -id=271A"},
		{"mkgrp", "mkgrp -name=devs"},
		{"mkusr", "mkusr -user=alice -pass=s3cr3t99 -grp=devs"},
		{"rep_sb", "rep -id=271A -path=sb.html -name=sb"},
		{"logout", "logout"},
	}

	for _, step := range steps {
		resp := execHTTPCommandInSession(t, mux, sid, step.cmd)
		if !resp.Success {
			t.Fatalf("comando %s fallo inesperadamente: %+v", step.label, resp)
		}
		assertNoInternalPath(step.label, resp)
		combined := resp.Output + "\n" + resp.Error
		if strings.Contains(combined, "s3cr3t99") {
			t.Fatalf("contrasena expuesta en respuesta de %s: %+v", step.label, resp)
		}
		if step.label == "login_root" && strings.Contains(combined, "123") {
			t.Fatalf("contrasena de root expuesta en respuesta de login: %+v", resp)
		}
		if step.label == "mounted" && !strings.Contains(resp.Output, "disks/VDIC-A.mia") {
			t.Fatalf("mounted debe mostrar ruta relativa segura disks/VDIC-A.mia, obtenido: %q", resp.Output)
		}
		if step.label == "mkfs" && !strings.Contains(resp.Output, "disks/VDIC-A.mia") {
			t.Fatalf("mkfs debe mostrar ruta relativa segura disks/VDIC-A.mia, obtenido: %q", resp.Output)
		}
	}

	// login fallido no debe reflejar la contrasena enviada ni rutas internas
	badLogin := execHTTPCommandInSession(t, mux, sid, "login -user=root -pass=wrongpw99 -id=271A")
	if badLogin.Success {
		t.Fatalf("login con contrasena incorrecta debio fallar")
	}
	assertNoInternalPath("bad_login", badLogin)
	if strings.Contains(badLogin.Output+badLogin.Error, "wrongpw99") {
		t.Fatalf("contrasena incorrecta expuesta en respuesta de error: %+v", badLogin)
	}

	// verificacion directa del sanitizador ante rutas absolutas y flags -pass
	sanitized := sanitizeHTTPText("error en " + workDir + string(filepath.Separator) + "secreto -pass=clavePrivada99")
	if strings.Contains(sanitized, workDir) || strings.Contains(sanitized, "clavePrivada99") {
		t.Fatalf("sanitizeHTTPText no oculto ruta interna o contrasena: %q", sanitized)
	}
	if !strings.Contains(sanitized, "[REDACTED]") {
		t.Fatalf("sanitizeHTTPText debio redactar el valor de -pass: %q", sanitized)
	}
}

func TestHTTPExecuteRequiresValidSessionID(t *testing.T) {
	t.Chdir(t.TempDir())
	mux, validID := newTestHTTPMuxAndSession(t)

	invalidHeaders := []string{
		"",
		"sesion-invalida",
		"../" + validID,
		strings.Repeat("a", 48), // formato valido pero inexistente
	}

	for _, hdr := range invalidHeaders {
		req := httptest.NewRequest(http.MethodPost, "/execute", strings.NewReader(`{"command":"mounted"}`))
		req.Header.Set("Content-Type", "application/json")
		if hdr != "" {
			req.Header.Set(headerSessionID, hdr)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("esperado HTTP 401 para X-Session-ID=%q, obtenido %d", hdr, rec.Code)
		}
	}

	// eliminar sesion valida mediante DELETE /session y comprobar que ya no puede ejecutar comandos
	delReq := httptest.NewRequest(http.MethodDelete, "/session", nil)
	delReq.Header.Set(headerSessionID, validID)
	delRec := httptest.NewRecorder()
	mux.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("esperado HTTP 200 en DELETE /session, obtenido %d", delRec.Code)
	}

	afterDelReq := httptest.NewRequest(http.MethodPost, "/execute", strings.NewReader(`{"command":"mounted"}`))
	afterDelReq.Header.Set("Content-Type", "application/json")
	afterDelReq.Header.Set(headerSessionID, validID)
	afterDelRec := httptest.NewRecorder()
	mux.ServeHTTP(afterDelRec, afterDelReq)
	if afterDelRec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado HTTP 401 tras eliminar la sesion, obtenido %d", afterDelRec.Code)
	}
}

func TestHTTPSessionIsolationAcrossDisksMountsUsersFilesAndReports(t *testing.T) {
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

	// preparar sesion A: disco, particion, montaje, formateo, usuario, archivo y reporte
	cmdsA := []string{
		"mkdisk -size=2 -unit=M -fit=FF",
		"fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=PartA",
		"mount -diskName=VDIC-A -name=PartA",
		"mkfs -id=271A -type=full",
		"login -user=root -pass=123 -id=271A",
		"mkgrp -name=equipoA",
		"mkusr -user=userA -pass=claveA -grp=equipoA",
		"mkfile -path=/secretoA.txt -size=12",
		"rep -id=271A -path=sbA.html -name=sb",
	}
	for _, cmd := range cmdsA {
		if resp := execHTTPCommandInSession(t, mux, sidA, cmd); !resp.Success {
			t.Fatalf("sesion A fallo en %q: %+v", cmd, resp)
		}
	}

	// colocar archivo de contenido autorizado solo en el workspace de la sesion A
	rootA, _ := wm.workspaceRootDir(sidA)
	rootB, _ := wm.workspaceRootDir(sidB)
	if err := os.WriteFile(filepath.Join(rootA, "content", "soloA.txt"), []byte("secreto_solo_A"), 0644); err != nil {
		t.Fatalf("no se pudo escribir content/soloA.txt en sesion A: %v", err)
	}

	// sesion B no debe ver montajes, usuarios ni discos de la sesion A
	mountedB := execHTTPCommandInSession(t, mux, sidB, "mounted")
	if !mountedB.Success || !strings.Contains(mountedB.Output, "No hay particiones montadas") {
		t.Fatalf("sesion B vio montajes de otra sesion: %+v", mountedB)
	}
	if resp := execHTTPCommandInSession(t, mux, sidB, "cat -file1=/secretoA.txt"); resp.Success {
		t.Fatalf("sesion B no debe tener sesion activa ni acceso a /secretoA.txt: %+v", resp)
	}
	if resp := execHTTPCommandInSession(t, mux, sidB, "login -user=userA -pass=claveA -id=271A"); resp.Success {
		t.Fatalf("sesion B no debe poder iniciar sesion en particion montada de sesion A: %+v", resp)
	}
	if resp := execHTTPCommandInSession(t, mux, sidB, "rmdisk -diskName=VDIC-A"); resp.Success {
		t.Fatalf("sesion B no debe ver ni eliminar el disco VDIC-A de sesion A: %+v", resp)
	}

	// crear entorno propio en sesion B con el mismo nombre de disco VDIC-A e ID 271A
	cmdsB := []string{
		"mkdisk -size=2 -unit=M -fit=FF",
		"fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=PartB",
		"mount -diskName=VDIC-A -name=PartB",
		"mkfs -id=271A -type=full",
		"login -user=root -pass=123 -id=271A",
		"mkfile -path=/archivoB.txt -size=8",
		"rep -id=271A -path=sbB.html -name=sb",
	}
	for _, cmd := range cmdsB {
		if resp := execHTTPCommandInSession(t, mux, sidB, cmd); !resp.Success {
			t.Fatalf("sesion B fallo en %q: %+v", cmd, resp)
		}
	}

	// sesion B no debe poder acceder a archivos de contenido, discos o reportes de sesion A via traversal
	crossSessionAttempts := []string{
		fmt.Sprintf("mkfile -path=/robo.txt -cont=../../%s/content/soloA.txt", sidA),
		"mkfile -path=/robo2.txt -cont=soloA.txt",
		fmt.Sprintf("rep -id=271A -path=../../%s/reports/sbA.html -name=sb", sidA),
		fmt.Sprintf("rmdisk -diskName=../../%s/disks/VDIC-A.mia", sidA),
		"cat -file1=/secretoA.txt",
	}
	for _, attempt := range crossSessionAttempts {
		if resp := execHTTPCommandInSession(t, mux, sidB, attempt); resp.Success {
			t.Fatalf("sesion B logro acceso entre sesiones con %q: %+v", attempt, resp)
		}
	}

	// verificar separacion fisica de reportes y discos en directorios distintos
	if _, err := os.Stat(filepath.Join(rootA, "reports", "sbA.html")); err != nil {
		t.Fatalf("reporte sbA.html debe existir en workspace A: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootB, "reports", "sbA.html")); !os.IsNotExist(err) {
		t.Fatalf("reporte sbA.html no debe existir en workspace B")
	}
	if _, err := os.Stat(filepath.Join(rootB, "reports", "sbB.html")); err != nil {
		t.Fatalf("reporte sbB.html debe existir en workspace B: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rootA, "reports", "sbB.html")); !os.IsNotExist(err) {
		t.Fatalf("reporte sbB.html no debe existir en workspace A")
	}

	// verificar que sesion A conserva su usuario y archivo intactos tras operar sesion B
	if resp := execHTTPCommandInSession(t, mux, sidA, "cat -file1=/secretoA.txt"); !resp.Success || !strings.Contains(resp.Output, "012345678901") {
		t.Fatalf("sesion A perdio integridad tras operaciones en sesion B: %+v", resp)
	}
	if resp := execHTTPCommandInSession(t, mux, sidA, "cat -file1=/archivoB.txt"); resp.Success {
		t.Fatalf("sesion A no debe ver /archivoB.txt perteneciente a sesion B: %+v", resp)
	}
}

func TestHTTPConcurrentMultiSessionIsolation(t *testing.T) {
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

	server := httptest.NewServer(newHTTPMuxWithManager(wm))
	defer server.Close()
	client := &http.Client{Timeout: 10 * time.Second}

	const sessionCount = 3
	var wg sync.WaitGroup
	errCh := make(chan string, sessionCount*4)

	for i := 0; i < sessionCount; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sid := createSessionOverNetwork(t, client, server.URL)
			partName := fmt.Sprintf("P%d", idx)
			fileName := fmt.Sprintf("/s%d.txt", idx)
			fileSize := 10 + idx*3
			reportName := fmt.Sprintf("rep_%d.html", idx)

			cmds := []string{
				"mkdisk -size=2 -unit=M -fit=FF",
				fmt.Sprintf("fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=%s", partName),
				fmt.Sprintf("mount -diskName=VDIC-A -name=%s", partName),
				"mkfs -id=271A -type=full",
				"login -user=root -pass=123 -id=271A",
				fmt.Sprintf("mkfile -path=%s -size=%d", fileName, fileSize),
				fmt.Sprintf("rep -id=271A -path=%s -name=sb", reportName),
			}
			for _, cmd := range cmds {
				resp, err := postExecuteOverNetwork(client, server.URL, sid, cmd)
				if err != nil || !resp.Success {
					errCh <- fmt.Sprintf("sesion %d comando %q fallo: err=%v resp=%+v", idx, cmd, err, resp)
					return
				}
			}

			// verificar que cada sesion solo ve su propio archivo y su propia particion
			mountedResp, err := postExecuteOverNetwork(client, server.URL, sid, "mounted")
			if err != nil || !mountedResp.Success || !strings.Contains(mountedResp.Output, "Nombre: "+partName) {
				errCh <- fmt.Sprintf("sesion %d mounted inconsistente: err=%v resp=%+v", idx, err, mountedResp)
				return
			}
			catResp, err := postExecuteOverNetwork(client, server.URL, sid, "cat -file1="+fileName)
			if err != nil || !catResp.Success {
				errCh <- fmt.Sprintf("sesion %d cat fallo: err=%v resp=%+v", idx, err, catResp)
				return
			}
			otherFile := fmt.Sprintf("/s%d.txt", (idx+1)%sessionCount)
			otherResp, err := postExecuteOverNetwork(client, server.URL, sid, "cat -file1="+otherFile)
			if err != nil || otherResp.Success {
				errCh <- fmt.Sprintf("sesion %d vio archivo %s de otra sesion: err=%v resp=%+v", idx, otherFile, err, otherResp)
			}
		}(i)
	}

	wg.Wait()
	close(errCh)
	for msg := range errCh {
		t.Fatal(msg)
	}
}

func TestHTTPUnmountRespectsActiveSessionAndWorkspaceIsolation(t *testing.T) {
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

	setupCmds := []string{
		"mkdisk -size=2 -unit=M -fit=FF",
		"fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=Part1",
		"mount -diskName=VDIC-A -name=Part1",
		"mkfs -id=271A -type=full",
		"login -user=root -pass=123 -id=271A",
	}
	for _, cmd := range setupCmds {
		if resp := execHTTPCommandInSession(t, mux, sidA, cmd); !resp.Success {
			t.Fatalf("setup sesion A fallo en %q: %+v", cmd, resp)
		}
		if resp := execHTTPCommandInSession(t, mux, sidB, cmd); !resp.Success {
			t.Fatalf("setup sesion B fallo en %q: %+v", cmd, resp)
		}
	}

	// sesion A no puede desmontar mientras tenga sesion activa
	blockedA := execHTTPCommandInSession(t, mux, sidA, "unmount -id=271A")
	if blockedA.Success || !strings.Contains(blockedA.Error, "logout") {
		t.Fatalf("unmount con sesion activa en A debio fallar pidiendo logout: %+v", blockedA)
	}

	// tras logout en A, unmount desmonta 271A en A sin afectar a B
	if resp := execHTTPCommandInSession(t, mux, sidA, "logout"); !resp.Success {
		t.Fatalf("logout en A fallo: %+v", resp)
	}
	if resp := execHTTPCommandInSession(t, mux, sidA, "unmount -id=271A"); !resp.Success {
		t.Fatalf("unmount en A tras logout fallo: %+v", resp)
	}
	mountedA := execHTTPCommandInSession(t, mux, sidA, "mounted")
	if !mountedA.Success || !strings.Contains(mountedA.Output, "No hay particiones montadas") {
		t.Fatalf("sesion A aun reporta particiones montadas tras unmount: %+v", mountedA)
	}

	// sesion B debe mantener intacta su particion montada 271A y su sesion root
	mountedB := execHTTPCommandInSession(t, mux, sidB, "mounted")
	if !mountedB.Success || !strings.Contains(mountedB.Output, "ID: 271A") {
		t.Fatalf("unmount en sesion A afecto el montaje de sesion B: %+v", mountedB)
	}
	if resp := execHTTPCommandInSession(t, mux, sidB, "mkfile -path=/okB.txt -size=5"); !resp.Success {
		t.Fatalf("sesion B debio seguir operativa tras unmount en sesion A: %+v", resp)
	}
}

func TestServerListenConfigDefaultsToLocalhostAndSupportsEnv(t *testing.T) {
	t.Setenv(envServerHost, "")
	t.Setenv(envServerPort, "")
	t.Setenv(envPortFallback, "")

	if host := resolveServerHost(); host != "127.0.0.1" {
		t.Fatalf("host predeterminado esperado 127.0.0.1, obtenido %q", host)
	}
	if port := resolveServerPort(""); port != "8080" {
		t.Fatalf("puerto predeterminado esperado 8080, obtenido %q", port)
	}

	t.Setenv(envServerHost, "0.0.0.0")
	t.Setenv(envServerPort, "9090")
	if host := resolveServerHost(); host != "0.0.0.0" {
		t.Fatalf("SERVER_HOST esperado 0.0.0.0, obtenido %q", host)
	}
	if port := resolveServerPort(""); port != "9090" {
		t.Fatalf("SERVER_PORT esperado 9090, obtenido %q", port)
	}
	if port := resolveServerPort("7070"); port != "7070" {
		t.Fatalf("el flag -port debe tener prioridad sobre variables de entorno, obtenido %q", port)
	}
}
