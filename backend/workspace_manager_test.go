package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestWorkspaceManagerCreatesIsolatedDirectoriesAndSecureIDs(t *testing.T) {
	baseDir := t.TempDir()
	wm, err := NewWorkspaceManager(WorkspaceManagerConfig{
		BaseDir:            baseDir,
		MaxActiveSessions:  10,
		MaxDisksPerSession: 5,
		MaxStorageBytes:    10 * 1024 * 1024,
		SessionTTL:         10 * time.Minute,
	})
	if err != nil {
		t.Fatalf("error inicializando WorkspaceManager: %v", err)
	}
	t.Cleanup(wm.CloseAll)

	metaA, err := wm.CreateSession()
	if err != nil {
		t.Fatalf("error creando sesion A: %v", err)
	}
	metaB, err := wm.CreateSession()
	if err != nil {
		t.Fatalf("error creando sesion B: %v", err)
	}

	if !isValidSessionID(metaA.SessionID) || !isValidSessionID(metaB.SessionID) {
		t.Fatalf("identificadores generados no cumplen formato seguro: A=%q B=%q", metaA.SessionID, metaB.SessionID)
	}
	if metaA.SessionID == metaB.SessionID {
		t.Fatalf("se generaron identificadores de sesion duplicados: %q", metaA.SessionID)
	}

	rootA, ok := wm.workspaceRootDir(metaA.SessionID)
	if !ok {
		t.Fatalf("no se encontro ruta de workspace A")
	}
	rootB, ok := wm.workspaceRootDir(metaB.SessionID)
	if !ok {
		t.Fatalf("no se encontro ruta de workspace B")
	}
	if rootA == rootB {
		t.Fatalf("ambas sesiones comparten el mismo directorio raiz: %q", rootA)
	}

	for _, root := range []string{rootA, rootB} {
		for _, sub := range []string{"disks", "reports", "content"} {
			info, statErr := os.Stat(filepath.Join(root, sub))
			if statErr != nil || !info.IsDir() {
				t.Fatalf("subdirectorio esperado %s no existe en %s: %v", sub, root, statErr)
			}
		}
	}

	// validar rechazo de identificadores manipulados o traversal
	invalidIDs := []string{
		"",
		"short",
		"../" + metaA.SessionID,
		"../../etc/passwd",
		"GGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGG",
		metaA.SessionID + "/../" + metaB.SessionID,
	}
	for _, badID := range invalidIDs {
		if _, _, acqErr := wm.AcquireSession(badID); !errors.Is(acqErr, ErrInvalidSessionID) {
			t.Errorf("esperado ErrInvalidSessionID para %q, obtenido %v", badID, acqErr)
		}
		if _, getErr := wm.GetSessionMetadata(badID); !errors.Is(getErr, ErrInvalidSessionID) {
			t.Errorf("GetSessionMetadata debio rechazar %q con ErrInvalidSessionID, obtenido %v", badID, getErr)
		}
	}
}

func TestWorkspaceManagerEnforcesActiveSessionLimitAndRecoversOnExpiration(t *testing.T) {
	baseDir := t.TempDir()
	var clockMu sync.Mutex
	currentTime := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return currentTime
	}
	advanceClock := func(d time.Duration) {
		clockMu.Lock()
		currentTime = currentTime.Add(d)
		clockMu.Unlock()
	}

	wm, err := NewWorkspaceManager(WorkspaceManagerConfig{
		BaseDir:            baseDir,
		MaxActiveSessions:  2,
		MaxDisksPerSession: 3,
		MaxStorageBytes:    5 * 1024 * 1024,
		SessionTTL:         5 * time.Minute,
		Now:                nowFn,
	})
	if err != nil {
		t.Fatalf("error inicializando WorkspaceManager: %v", err)
	}
	t.Cleanup(wm.CloseAll)

	mux := newHTTPMuxWithManager(wm)
	sid1 := createTestSessionOnMux(t, mux)
	sid2 := createTestSessionOnMux(t, mux)

	root1, _ := wm.workspaceRootDir(sid1)
	root2, _ := wm.workspaceRootDir(sid2)

	// la tercera sesion debe ser rechazada con HTTP 429 al alcanzar el limite
	req3 := httptest.NewRequest(http.MethodPost, "/session", nil)
	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusTooManyRequests {
		t.Fatalf("esperado HTTP 429 al superar MaxActiveSessions, obtenido %d: %s", rec3.Code, rec3.Body.String())
	}
	var errResp SessionResponse
	if err := json.NewDecoder(rec3.Body).Decode(&errResp); err != nil || errResp.Success || errResp.Error == "" {
		t.Fatalf("respuesta JSON invalida para 429: %+v err=%v", errResp, err)
	}

	// avanzar el reloj por encima del TTL: POST /session debe limpiar sesiones expiradas y permitir nueva sesion
	advanceClock(6 * time.Minute)
	sid3 := createTestSessionOnMux(t, mux)
	if !isValidSessionID(sid3) {
		t.Fatalf("sesion recuperada tras expiracion invalida: %q", sid3)
	}

	// verificar eliminacion fisica de los espacios de trabajo expirados
	if _, statErr := os.Stat(root1); !os.IsNotExist(statErr) {
		t.Fatalf("el workspace expirado 1 debio eliminarse fisicamente")
	}
	if _, statErr := os.Stat(root2); !os.IsNotExist(statErr) {
		t.Fatalf("el workspace expirado 2 debio eliminarse fisicamente")
	}

	// las sesiones expiradas deben ser rechazadas con 401 al ejecutar comandos
	execOld := httptest.NewRequest(http.MethodPost, "/execute", strings.NewReader(`{"command":"mounted"}`))
	execOld.Header.Set("Content-Type", "application/json")
	execOld.Header.Set(headerSessionID, sid1)
	execOldRec := httptest.NewRecorder()
	mux.ServeHTTP(execOldRec, execOld)
	if execOldRec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado HTTP 401 para sesion expirada, obtenido %d", execOldRec.Code)
	}
}

func TestWorkspaceEnforcesDiskCountAndStorageLimits(t *testing.T) {
	baseDir := t.TempDir()
	wm, err := NewWorkspaceManager(WorkspaceManagerConfig{
		BaseDir:            baseDir,
		MaxActiveSessions:  5,
		MaxDisksPerSession: 2,
		MaxStorageBytes:    3 * 1024 * 1024, // 3 MB
		SessionTTL:         10 * time.Minute,
	})
	if err != nil {
		t.Fatalf("error inicializando WorkspaceManager: %v", err)
	}
	t.Cleanup(wm.CloseAll)

	mux := newHTTPMuxWithManager(wm)
	sid := createTestSessionOnMux(t, mux)
	rootDir, _ := wm.workspaceRootDir(sid)

	// un solo disco mayor al limite de almacenamiento (4 MB > 3 MB) debe rechazarse sin dejar archivos
	if resp := execHTTPCommandInSession(t, mux, sid, "mkdisk -size=4 -unit=M -fit=FF"); resp.Success {
		t.Fatalf("mkdisk de 4 MB debio fallar con limite de 3 MB: %+v", resp)
	}
	entries, _ := os.ReadDir(filepath.Join(rootDir, "disks"))
	if len(entries) != 0 {
		t.Fatalf("un mkdisk rechazado por limite no debe dejar discos residuales, encontrados: %d", len(entries))
	}

	// crear 2 discos de 1 MB (2 MB total, 2/2 discos)
	if resp := execHTTPCommandInSession(t, mux, sid, "mkdisk -size=1 -unit=M -fit=FF"); !resp.Success {
		t.Fatalf("primer mkdisk valido fallo: %+v", resp)
	}
	if resp := execHTTPCommandInSession(t, mux, sid, "mkdisk -size=1 -unit=M -fit=FF"); !resp.Success {
		t.Fatalf("segundo mkdisk valido fallo: %+v", resp)
	}

	// un tercer disco debe fallar por limite de cantidad de discos (2/2)
	thirdResp := execHTTPCommandInSession(t, mux, sid, "mkdisk -size=512 -unit=K -fit=FF")
	if thirdResp.Success || !strings.Contains(thirdResp.Error, "limite de discos") {
		t.Fatalf("tercer disco debio fallar por limite de cantidad de discos: %+v", thirdResp)
	}

	// eliminar un disco y verificar limite acumulado de almacenamiento (1 MB usado + 3 MB = 4 MB > 3 MB)
	if resp := execHTTPCommandInSession(t, mux, sid, "rmdisk -diskName=VDIC-B"); !resp.Success {
		t.Fatalf("rmdisk VDIC-B fallo: %+v", resp)
	}
	overStorage := execHTTPCommandInSession(t, mux, sid, "mkdisk -size=3 -unit=M -fit=FF")
	if overStorage.Success || !strings.Contains(overStorage.Error, "limite de almacenamiento") {
		t.Fatalf("mkdisk acumulado que excede 3 MB debio rechazarse: %+v", overStorage)
	}

	// crear disco de 2 MB exactos (1 MB + 2 MB = 3 MB exactos) debe permitirse
	if resp := execHTTPCommandInSession(t, mux, sid, "mkdisk -size=2 -unit=M -fit=FF"); !resp.Success {
		t.Fatalf("mkdisk de 2 MB dentro del limite exacto de 3 MB debio permitirse: %+v", resp)
	}

	// con 3 MB ya ocupados al 100%, generar un reporte HTML debe rechazarse por limite de almacenamiento
	if resp := execHTTPCommandInSession(t, mux, sid, "fdisk -size=512 -unit=K -diskName=VDIC-A -type=P -fit=FF -name=P1"); !resp.Success {
		t.Fatalf("fdisk fallo: %+v", resp)
	}
	if resp := execHTTPCommandInSession(t, mux, sid, "mount -diskName=VDIC-A -name=P1"); !resp.Success {
		t.Fatalf("mount fallo: %+v", resp)
	}
	if resp := execHTTPCommandInSession(t, mux, sid, "mkfs -id=271A -type=full"); !resp.Success {
		t.Fatalf("mkfs fallo: %+v", resp)
	}
	repResp := execHTTPCommandInSession(t, mux, sid, "rep -id=271A -path=sb.html -name=sb")
	if repResp.Success || !strings.Contains(repResp.Error, "limite de almacenamiento") {
		t.Fatalf("reporte que supera el limite de almacenamiento del workspace debio rechazarse: %+v", repResp)
	}
}

func TestCleanupExpiredRemovesInactiveWorkspacesAndProtectsActiveOperations(t *testing.T) {
	baseDir := t.TempDir()
	var clockMu sync.Mutex
	currentTime := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return currentTime
	}
	advanceClock := func(d time.Duration) {
		clockMu.Lock()
		currentTime = currentTime.Add(d)
		clockMu.Unlock()
	}

	wm, err := NewWorkspaceManager(WorkspaceManagerConfig{
		BaseDir:            baseDir,
		MaxActiveSessions:  5,
		MaxDisksPerSession: 3,
		MaxStorageBytes:    5 * 1024 * 1024,
		SessionTTL:         2 * time.Minute,
		Now:                nowFn,
	})
	if err != nil {
		t.Fatalf("error inicializando WorkspaceManager: %v", err)
	}
	t.Cleanup(wm.CloseAll)

	mux := newHTTPMuxWithManager(wm)
	sidActive := createTestSessionOnMux(t, mux)
	sidIdle := createTestSessionOnMux(t, mux)

	// crear discos fisicos en ambas sesiones
	if resp := execHTTPCommandInSession(t, mux, sidActive, "mkdisk -size=1 -unit=M -fit=FF"); !resp.Success {
		t.Fatalf("mkdisk en sesion activa fallo: %+v", resp)
	}
	if resp := execHTTPCommandInSession(t, mux, sidIdle, "mkdisk -size=1 -unit=M -fit=FF"); !resp.Success {
		t.Fatalf("mkdisk en sesion inactiva fallo: %+v", resp)
	}

	rootActive, _ := wm.workspaceRootDir(sidActive)
	rootIdle, _ := wm.workspaceRootDir(sidIdle)
	activeDiskPath := filepath.Join(rootActive, "disks", "VDIC-A.mia")

	// simular una operacion activa en curso sobre sidActive
	_, releaseActive, err := wm.AcquireSession(sidActive)
	if err != nil {
		t.Fatalf("error adquiriendo sesion activa: %v", err)
	}

	// avanzar el reloj por encima del TTL para ambas sesiones
	advanceClock(5 * time.Minute)

	// ejecutar limpieza: debe eliminar sidIdle pero proteger sidActive
	removed := wm.CleanupExpired()
	if removed != 1 {
		t.Fatalf("esperado 1 workspace eliminado (solo el inactivo), eliminados: %d", removed)
	}
	if _, statErr := os.Stat(rootIdle); !os.IsNotExist(statErr) {
		t.Fatalf("el workspace inactivo expirado debio ser eliminado")
	}
	if _, statErr := os.Stat(activeDiskPath); statErr != nil {
		t.Fatalf("el workspace con operacion activa NO debio eliminarse: %v", statErr)
	}

	// incluso si se solicita DeleteSession mientras hay una operacion activa, debe diferir la eliminacion
	if err := wm.DeleteSession(sidActive); err != nil {
		t.Fatalf("DeleteSession sobre sesion activa fallo: %v", err)
	}
	if _, statErr := os.Stat(activeDiskPath); statErr != nil {
		t.Fatalf("DeleteSession no debe borrar el disco mientras ActiveOps > 0: %v", statErr)
	}

	// al finalizar la operacion activa, la eliminacion diferida debe limpiar el workspace de forma segura
	releaseActive()
	if _, statErr := os.Stat(rootActive); !os.IsNotExist(statErr) {
		t.Fatalf("el workspace marcado para eliminacion debio borrarse al finalizar la operacion activa")
	}
	if count := wm.ActiveSessionCount(); count != 0 {
		t.Fatalf("esperadas 0 sesiones activas tras liberar y limpiar, obtenidas %d", count)
	}
}

func TestBackgroundReaperCleansUpExpiredSessionsAutomatically(t *testing.T) {
	baseDir := t.TempDir()
	wm, err := NewWorkspaceManager(WorkspaceManagerConfig{
		BaseDir:            baseDir,
		MaxActiveSessions:  5,
		MaxDisksPerSession: 3,
		MaxStorageBytes:    5 * 1024 * 1024,
		SessionTTL:         60 * time.Millisecond,
		CleanupInterval:    20 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("error inicializando WorkspaceManager: %v", err)
	}
	stopCh := make(chan struct{})
	defer close(stopCh)
	wm.StartReaper(stopCh)

	mux := newHTTPMuxWithManager(wm)
	sid := createTestSessionOnMux(t, mux)
	rootDir, _ := wm.workspaceRootDir(sid)

	if resp := execHTTPCommandInSession(t, mux, sid, "mkdisk -size=100 -unit=K -fit=FF"); !resp.Success {
		t.Fatalf("mkdisk fallo: %+v", resp)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if wm.ActiveSessionCount() == 0 {
			if _, statErr := os.Stat(rootDir); os.IsNotExist(statErr) {
				return
			}
		}
		time.Sleep(25 * time.Millisecond)
	}

	t.Fatalf("el reaper en segundo plano no limpio la sesion expirada (activas=%d, root=%s)", wm.ActiveSessionCount(), rootDir)
}
