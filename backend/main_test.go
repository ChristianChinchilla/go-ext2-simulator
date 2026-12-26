package main

import (
	"backend/commands"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func execHTTPCommandForTest(t *testing.T, cmd string) CommandResponse {
	t.Helper()

	payload, err := json.Marshal(CommandRequest{Command: cmd})
	if err != nil {
		t.Fatalf("error serializando comando: %v", err)
	}

	done := make(chan CommandResponse, 1)
	go func() {
		req := httptest.NewRequest(http.MethodPost, "/execute", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		executeCommandHandler(rec, req)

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

	execHTTPCommandForTest(t, "mkdisk -size=5 -unit=M -fit=FF")
	execHTTPCommandForTest(t, "fdisk -size=2 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=Part1")
	execHTTPCommandForTest(t, "mount -diskName=VDIC-A -name=Part1")
	execHTTPCommandForTest(t, "mkfs -id=271A -type=full")
	execHTTPCommandForTest(t, "login -user=root -pass=123 -id=271A")

	createResp := execHTTPCommandForTest(t, "mkfile -path=/reporte.txt -size=10")
	if !createResp.Success {
		t.Fatalf("fallo la creacion inicial: error=%q output=%q", createResp.Error, createResp.Output)
	}

	// sin confirmacion explicita debe terminar de inmediato rechazando la sobrescritura
	rejectResp := execHTTPCommandForTest(t, "mkfile -path=/reporte.txt -size=16")
	if rejectResp.Success {
		t.Fatalf("se esperaba rechazo al sobrescribir sin -f/-overwrite")
	}
	if !strings.Contains(rejectResp.Error, "-f") {
		t.Fatalf("mensaje de error inesperado: %q", rejectResp.Error)
	}

	// con -overwrite debe sobrescribir sin bloquear
	forceResp := execHTTPCommandForTest(t, "mkfile -path=/reporte.txt -size=16 -overwrite")
	if !forceResp.Success {
		t.Fatalf("fallo la sobrescritura confirmada con -overwrite: error=%q output=%q", forceResp.Error, forceResp.Output)
	}

	catResp := execHTTPCommandForTest(t, "cat -file1=/reporte.txt")
	if !catResp.Success || !strings.Contains(catResp.Output, "0123456789012345") {
		t.Fatalf("cat no devolvio el nuevo contenido tras sobrescribir: success=%v output=%q err=%q", catResp.Success, catResp.Output, catResp.Error)
	}
}

func TestHTTPExecuteErrorResponsesForAllCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	commands.ResetRuntimeState()
	t.Cleanup(commands.ResetRuntimeState)

	// metodo HTTP invalido (GET -> 405 JSON)
	getReq := httptest.NewRequest(http.MethodGet, "/execute", nil)
	getRec := httptest.NewRecorder()
	executeCommandHandler(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("esperado HTTP 405 para GET /execute, obtenido %d", getRec.Code)
	}
	var getResp CommandResponse
	if err := json.NewDecoder(getRec.Body).Decode(&getResp); err != nil || getResp.Success || getResp.Error == "" {
		t.Fatalf("respuesta JSON invalida para 405: %+v err=%v", getResp, err)
	}

	// JSON mal formado (400 JSON)
	badReq := httptest.NewRequest(http.MethodPost, "/execute", strings.NewReader("{bad json"))
	badRec := httptest.NewRecorder()
	executeCommandHandler(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("esperado HTTP 400 para JSON invalido, obtenido %d", badRec.Code)
	}

	// errores de negocio antes de crear disco/sesion
	repPath := filepath.Join(t.TempDir(), "out.html")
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
		resp := execHTTPCommandForTest(t, cmd)
		if resp.Success {
			t.Errorf("el comando fallido %q devolvio success=true (output=%q)", cmd, resp.Output)
		}
		if strings.TrimSpace(resp.Error) == "" {
			t.Errorf("el comando fallido %q no incluyo mensaje en Error", cmd)
		}
	}

	// preparar entorno valido y probar errores de negocio con disco y sesion activa
	if r := execHTTPCommandForTest(t, "mkdisk -size=2 -unit=M -fit=FF"); !r.Success {
		t.Fatalf("setup mkdisk fallo: %+v", r)
	}
	if r := execHTTPCommandForTest(t, "fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -name=P1"); !r.Success {
		t.Fatalf("setup fdisk fallo: %+v", r)
	}
	if r := execHTTPCommandForTest(t, "mount -diskName=VDIC-A -name=P1"); !r.Success {
		t.Fatalf("setup mount fallo: %+v", r)
	}
	if r := execHTTPCommandForTest(t, "mkfs -id=271A -type=full"); !r.Success {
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
		resp := execHTTPCommandForTest(t, cmd)
		if resp.Success || strings.TrimSpace(resp.Error) == "" {
			t.Errorf("esperado success=false con error para %q, obtenido: %+v", cmd, resp)
		}
	}

	// iniciar sesion con root y validar errores de archivos/usuarios/permisos
	if r := execHTTPCommandForTest(t, "login -user=root -pass=123 -id=271A"); !r.Success {
		t.Fatalf("setup login fallo: %+v", r)
	}
	failingWithSession := []string{
		"mkusr -user=alice -pass=123 -grp=inexistente",
		"mkdir -path=/noexiste/sub",
		"mkfile -path=/grande.txt -size=1000",
		"cat -file1=/inexistente.txt",
	}
	for _, cmd := range failingWithSession {
		resp := execHTTPCommandForTest(t, cmd)
		if resp.Success || strings.TrimSpace(resp.Error) == "" {
			t.Errorf("esperado success=false con error para %q, obtenido: %+v", cmd, resp)
		}
	}
}

func TestHTTPExecuteHandlesCommentsAndInlineComments(t *testing.T) {
	t.Chdir(t.TempDir())
	commands.ResetRuntimeState()
	t.Cleanup(commands.ResetRuntimeState)

	commentResp := execHTTPCommandForTest(t, "# solo un comentario")
	if !commentResp.Success {
		t.Fatalf("un comentario puro no debe fallar: %+v", commentResp)
	}

	inlineResp := execHTTPCommandForTest(t, "mkdisk -size=1 -unit=M -fit=FF # comentario inline")
	if !inlineResp.Success {
		t.Fatalf("un comando con comentario inline debe ejecutarse correctamente: %+v", inlineResp)
	}
}
