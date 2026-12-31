package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func listDisksInSession(t *testing.T, mux *http.ServeMux, sessionID string) (DisksListResponse, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/disks", nil)
	if sessionID != "" {
		req.Header.Set(headerSessionID, sessionID)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperado HTTP 200 en GET /disks, obtenido %d: %s", rec.Code, rec.Body.String())
	}

	rawBody := rec.Body.String()
	var resp DisksListResponse
	if err := json.Unmarshal([]byte(rawBody), &resp); err != nil {
		t.Fatalf("error decodificando GET /disks: %v", err)
	}
	return resp, rawBody
}

func TestHTTPDisksReturnsRealBinaryMetadataWithoutDoubleCountingLogicals(t *testing.T) {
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
	initial, _ := listDisksInSession(t, mux, sidA)
	if !initial.Success || len(initial.Disks) != 0 {
		t.Fatalf("esperado listado inicial vacio de discos, obtenido: %+v", initial)
	}

	// crear disco de 5 MB con primaria de 1 MB, extendida de 2 MB y dos logicas (512 KB y 256 KB)
	setupA := []string{
		"mkdisk -size=5 -unit=M -fit=FF",
		"fdisk -size=1 -unit=M -diskName=VDIC-A -type=P -fit=FF -name=Prim1",
		"fdisk -size=2 -unit=M -diskName=VDIC-A -type=E -fit=FF -name=Ext1",
		"fdisk -size=512 -unit=K -diskName=VDIC-A -type=L -fit=FF -name=LogA",
		"fdisk -size=256 -unit=K -diskName=VDIC-A -type=L -fit=FF -name=LogB",
		"mount -diskName=VDIC-A -name=Prim1",
		"mkfs -id=271A -type=full",
		"login -user=root -pass=123 -id=271A",
	}
	for _, cmd := range setupA {
		if resp := execHTTPCommandInSession(t, mux, sidA, cmd); !resp.Success {
			t.Fatalf("setup A fallo en %q: %+v", cmd, resp)
		}
	}

	respA, rawBodyA := listDisksInSession(t, mux, sidA)
	if !respA.Success || len(respA.Disks) != 1 {
		t.Fatalf("esperado 1 disco en sesion A, obtenido: %+v", respA)
	}

	// verificar que no se exponen rutas internas del servidor ni sessionId
	if strings.Contains(rawBodyA, baseDir) || strings.Contains(rawBodyA, filepath.ToSlash(baseDir)) || strings.Contains(rawBodyA, sidA) {
		t.Fatalf("GET /disks expuso rutas internas del servidor o sessionId: %s", rawBodyA)
	}

	disk := respA.Disks[0]
	const (
		expectedTotal = int64(5 * 1024 * 1024)
		expectedUsed  = int64(512 + 1*1024*1024 + 2*1024*1024) // MBR + Prim1 + Ext1 (sin sumar LogA ni LogB dos veces)
		expectedFree  = expectedTotal - expectedUsed
	)
	if disk.Name != "VDIC-A.mia" || disk.Corrupted {
		t.Fatalf("disco inesperado o marcado corrupto: %+v", disk)
	}
	if disk.TotalSize != expectedTotal || disk.UsedSize != expectedUsed || disk.FreeSize != expectedFree {
		t.Fatalf("contabilidad de espacio incorrecta: total=%d used=%d free=%d (esperado total=%d used=%d free=%d)",
			disk.TotalSize, disk.UsedSize, disk.FreeSize, expectedTotal, expectedUsed, expectedFree)
	}
	if disk.MountedCount != 1 {
		t.Fatalf("esperado MountedCount=1, obtenido %d", disk.MountedCount)
	}
	if len(disk.Partitions) != 2 {
		t.Fatalf("esperadas 2 particiones MBR (Prim1 y Ext1), obtenidas %d", len(disk.Partitions))
	}

	prim := disk.Partitions[0]
	if prim.Name != "Prim1" || prim.Type != "P" || !prim.Mounted || prim.MountID != "271A" || !prim.HasSession {
		t.Fatalf("estado de Prim1 incorrecto: %+v", prim)
	}

	ext := disk.Partitions[1]
	if ext.Name != "Ext1" || ext.Type != "E" || len(ext.Logical) != 2 {
		t.Fatalf("particion extendida/logicas incorrectas: %+v", ext)
	}
	if ext.Logical[0].Name != "LogA" || ext.Logical[1].Name != "LogB" {
		t.Fatalf("nombres de particiones logicas inesperados: %+v", ext.Logical)
	}

	// verificar que la suma exacta de los segmentos visuales coincide con TotalSize
	var segSum int64
	hasLogicalSeg := false
	for _, seg := range disk.Segments {
		segSum += seg.Size
		if seg.Type == "logical" {
			hasLogicalSeg = true
		}
	}
	if segSum != disk.TotalSize {
		t.Fatalf("suma de segmentos (%d) != TotalSize (%d)", segSum, disk.TotalSize)
	}
	if !hasLogicalSeg {
		t.Fatalf("los segmentos del disco no incluyen particiones logicas: %+v", disk.Segments)
	}

	// cerrar sesion y desmontar -> GET /disks debe reflejar Mounted=false y MountedCount=0
	if resp := execHTTPCommandInSession(t, mux, sidA, "logout"); !resp.Success {
		t.Fatalf("logout fallo: %+v", resp)
	}
	if resp := execHTTPCommandInSession(t, mux, sidA, "unmount -id=271A"); !resp.Success {
		t.Fatalf("unmount fallo: %+v", resp)
	}
	afterUnmount, _ := listDisksInSession(t, mux, sidA)
	if afterUnmount.Disks[0].MountedCount != 0 || afterUnmount.Disks[0].Partitions[0].Mounted || afterUnmount.Disks[0].Partitions[0].HasSession {
		t.Fatalf("GET /disks no actualizo estado tras unmount: %+v", afterUnmount.Disks[0])
	}

	// sesion B no debe ver discos de sesion A
	respB, _ := listDisksInSession(t, mux, sidB)
	if !respB.Success || len(respB.Disks) != 0 {
		t.Fatalf("sesion B vio discos pertenecientes a sesion A: %+v", respB)
	}
}

func TestHTTPDisksHandlesCorruptedDisksAndSecurityChecks(t *testing.T) {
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
	sid := createTestSessionOnMux(t, mux)

	// sin X-Session-ID o con sesion invalida -> 401
	for _, hdr := range []string{"", "invalida", strings.Repeat("b", 48)} {
		req := httptest.NewRequest(http.MethodGet, "/disks", nil)
		if hdr != "" {
			req.Header.Set(headerSessionID, hdr)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("esperado HTTP 401 para X-Session-ID=%q en GET /disks, obtenido %d", hdr, rec.Code)
		}
	}

	// metodo POST no permitido -> 405
	postReq := httptest.NewRequest(http.MethodPost, "/disks", nil)
	postReq.Header.Set(headerSessionID, sid)
	postRec := httptest.NewRecorder()
	mux.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("esperado HTTP 405 para POST /disks, obtenido %d", postRec.Code)
	}

	// crear un disco valido y dos archivos .mia corruptos (truncado y MBR con ceros/tamano invalido)
	if resp := execHTTPCommandInSession(t, mux, sid, "mkdisk -size=1 -unit=M -fit=FF"); !resp.Success {
		t.Fatalf("mkdisk valido fallo: %+v", resp)
	}
	rootDir, _ := wm.workspaceRootDir(sid)
	if err := os.WriteFile(filepath.Join(rootDir, "disks", "CORRUPTO-1.mia"), []byte("corto"), 0644); err != nil {
		t.Fatalf("error creando disco truncado: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "disks", "CORRUPTO-2.mia"), make([]byte, 1024), 0644); err != nil {
		t.Fatalf("error creando disco con MBR invalido: %v", err)
	}

	resp, raw := listDisksInSession(t, mux, sid)
	if !resp.Success || len(resp.Disks) != 3 {
		t.Fatalf("esperados 3 discos (1 valido y 2 marcados corruptos), obtenido: %+v", resp)
	}
	if strings.Contains(raw, baseDir) || strings.Contains(raw, sid) {
		t.Fatalf("fuga de ruta interna al reportar discos corruptos: %s", raw)
	}

	corruptedByName := make(map[string]bool)
	for _, d := range resp.Disks {
		corruptedByName[d.Name] = d.Corrupted
	}
	if corruptedByName["VDIC-A.mia"] {
		t.Fatalf("VDIC-A.mia valido no debio marcarse corrupto")
	}
	if !corruptedByName["CORRUPTO-1.mia"] || !corruptedByName["CORRUPTO-2.mia"] {
		t.Fatalf("discos corruptos no fueron detectados correctamente: %+v", corruptedByName)
	}
}
