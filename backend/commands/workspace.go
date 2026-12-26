package commands

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// limites configurables de recursos por espacio de trabajo
type WorkspaceLimits struct {
	MaxDisks        int
	MaxStorageBytes int64
}

// estado aislado de ejecucion para una sesion/workspace independiente
type RuntimeContext struct {
	DisksDir          string
	ReportsDir        string
	ContentDir        string
	Limits            WorkspaceLimits
	MountedPartitions []MountedPartition
	DiskCounters      map[string]int
	DiskLetters       map[string]byte
	CurrentSession    *Session
}

var (
	sessionExecMu sync.Mutex
	activeRuntime *RuntimeContext
)

// construye un nuevo contexto de ejecucion aislado para un espacio de trabajo
func NewRuntimeContext(disksDir, reportsDir, contentDir string, limits WorkspaceLimits) *RuntimeContext {
	return &RuntimeContext{
		DisksDir:     disksDir,
		ReportsDir:   reportsDir,
		ContentDir:   contentDir,
		Limits:       limits,
		DiskCounters: make(map[string]int),
		DiskLetters:  make(map[string]byte),
	}
}

// ejecuta fn asociando temporalmente un RuntimeContext aislado sin afectar otras sesiones ni el modo CLI
func RunInRuntime(ctx *RuntimeContext, fn func() error) error {
	sessionExecMu.Lock()
	defer sessionExecMu.Unlock()

	prev := activeRuntime
	activeRuntime = ctx
	defer func() {
		activeRuntime = prev
	}()

	return fn()
}

func activeDisksDir() string {
	if activeRuntime != nil && strings.TrimSpace(activeRuntime.DisksDir) != "" {
		return activeRuntime.DisksDir
	}
	return DisksDirectory
}

func activeReportsDir() string {
	if activeRuntime != nil && strings.TrimSpace(activeRuntime.ReportsDir) != "" {
		return activeRuntime.ReportsDir
	}
	return ReportsDirectory
}

func activeContentDir() string {
	if activeRuntime != nil && strings.TrimSpace(activeRuntime.ContentDir) != "" {
		return activeRuntime.ContentDir
	}
	return ContentDirectory
}

func activeLimits() WorkspaceLimits {
	if activeRuntime != nil {
		return activeRuntime.Limits
	}
	return WorkspaceLimits{}
}

// cuenta los discos virtuales (.mia) existentes en el directorio de discos activo
func countDiskFilesInActiveWorkspace() (int, error) {
	disksDir := activeDisksDir()
	entries, err := os.ReadDir(disksDir)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("no se pudo consultar el directorio de discos")
	}

	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasSuffix(strings.ToLower(entry.Name()), ".mia") {
			count++
		}
	}
	return count, nil
}

// suma el tamano en bytes de los archivos regulares almacenados en un directorio sin seguir symlinks
func directoryStorageBytes(root string) (int64, error) {
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return 0, nil
	}

	var total int64
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if isRestrictedFileMode(d.Type()) {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if isRestrictedFileMode(info.Mode()) {
			return nil
		}
		total += info.Size()
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("no se pudo calcular el almacenamiento utilizado")
	}
	return total, nil
}

// calcula el uso total de almacenamiento del workspace activo (discos, reportes y contenido)
func calculateWorkspaceStorageBytes() (int64, error) {
	dirs := []string{activeDisksDir(), activeReportsDir(), activeContentDir()}
	seen := make(map[string]struct{}, len(dirs))
	var total int64

	for _, dir := range dirs {
		absDir, err := filepath.Abs(dir)
		if err != nil {
			continue
		}
		key := strings.ToLower(filepath.Clean(absDir))
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}

		size, err := directoryStorageBytes(absDir)
		if err != nil {
			return 0, err
		}
		total += size
	}

	return total, nil
}

// valida que el numero de discos no exceda el maximo permitido para la sesion activa
func ValidateWorkspaceDiskLimit() error {
	limits := activeLimits()
	if limits.MaxDisks <= 0 {
		return nil
	}

	currentCount, err := countDiskFilesInActiveWorkspace()
	if err != nil {
		return err
	}
	if currentCount >= limits.MaxDisks {
		return fmt.Errorf("limite de discos por sesion alcanzado (%d/%d)", currentCount, limits.MaxDisks)
	}
	return nil
}

// valida que agregar additionalBytes (o reemplazar replacingPath) no exceda el limite de almacenamiento del workspace
func ValidateWorkspaceStorageForAdditionalBytes(additionalBytes int64, replacingPath string) error {
	limits := activeLimits()
	if limits.MaxStorageBytes <= 0 {
		return nil
	}
	if additionalBytes < 0 {
		return nil
	}

	usedBytes, err := calculateWorkspaceStorageBytes()
	if err != nil {
		return err
	}

	var existingSize int64
	if replacingPath != "" {
		if info, statErr := os.Lstat(replacingPath); statErr == nil && !info.IsDir() && !isRestrictedFileMode(info.Mode()) {
			existingSize = info.Size()
		}
	}

	projected := usedBytes - existingSize + additionalBytes
	if projected > limits.MaxStorageBytes {
		return fmt.Errorf("limite de almacenamiento del espacio de trabajo excedido (%d/%d bytes)", projected, limits.MaxStorageBytes)
	}
	return nil
}
