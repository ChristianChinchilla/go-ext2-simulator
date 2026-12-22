package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	if !strings.Contains(catResp.Output, "0123456789012345") {
		t.Fatalf("cat no devolvio el nuevo contenido tras sobrescribir: %q", catResp.Output)
	}

	execHTTPCommandForTest(t, "logout")
}
