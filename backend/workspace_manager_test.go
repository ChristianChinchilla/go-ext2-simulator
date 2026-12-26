package main

import (
	"errors"
	"os"
	"path/filepath"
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
