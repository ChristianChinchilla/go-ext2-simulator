package commands

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const reportIDByteLength = 16 // 128 bits -> 32 caracteres hexadecimales

var (
	ErrInvalidReportID = errors.New("identificador de reporte invalido")
	ErrReportNotFound  = errors.New("reporte no encontrado en la sesion")
)

// metadatos seguros de un reporte generado dentro del espacio de trabajo
type ReportRecord struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Format      string    `json:"format"`
	DisplayPath string    `json:"displayPath"`
	SizeBytes   int64     `json:"sizeBytes"`
	UpdatedAt   time.Time `json:"updatedAt"`
	filePath    string
}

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

	reportsMu    sync.RWMutex
	reports      map[string]*ReportRecord
	reportByPath map[string]string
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
		reports:      make(map[string]*ReportRecord),
		reportByPath: make(map[string]string),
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

func generateOpaqueReportID() (string, error) {
	buf := make([]byte, reportIDByteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("no se pudo generar identificador de reporte")
	}
	return hex.EncodeToString(buf), nil
}

// valida que el identificador de reporte sea hexadecimal en minusculas de longitud exacta
func IsValidReportID(id string) bool {
	if len(id) != reportIDByteLength*2 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')
		if !isHex {
			return false
		}
	}
	return true
}

func normalizeReportType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "mbr":
		return "mbr"
	case "disk":
		return "disk"
	case "superblock", "sb":
		return "sb"
	case "inode":
		return "inode"
	case "block":
		return "block"
	case "bitmap_inode", "bm_inode":
		return "bm_inode"
	case "bitmap_block", "bm_block":
		return "bm_block"
	case "tree":
		return "tree"
	case "file":
		return "file"
	case "ls":
		return "ls"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

// registra o actualiza un reporte generado dentro del espacio de trabajo activo
func registerGeneratedReport(reportType string, outputPath string, sizeBytes int64) {
	if activeRuntime == nil {
		return
	}

	reportsBaseAbs, err := filepath.Abs(activeRuntime.ReportsDir)
	if err != nil {
		return
	}
	absOutput, err := filepath.Abs(outputPath)
	if err != nil || !isWithinDirectory(reportsBaseAbs, absOutput) {
		return
	}

	relPath, err := filepath.Rel(reportsBaseAbs, absOutput)
	if err != nil {
		return
	}
	pathKey := strings.ToLower(filepath.ToSlash(relPath))
	displayPath := filepath.ToSlash(filepath.Join("reports", relPath))

	format := "txt"
	if strings.HasSuffix(strings.ToLower(absOutput), ".html") {
		format = "html"
	}

	activeRuntime.reportsMu.Lock()
	defer activeRuntime.reportsMu.Unlock()

	if activeRuntime.reports == nil {
		activeRuntime.reports = make(map[string]*ReportRecord)
	}
	if activeRuntime.reportByPath == nil {
		activeRuntime.reportByPath = make(map[string]string)
	}

	id, exists := activeRuntime.reportByPath[pathKey]
	if !exists || !IsValidReportID(id) {
		newID, genErr := generateOpaqueReportID()
		if genErr != nil {
			return
		}
		for activeRuntime.reports[newID] != nil {
			newID, genErr = generateOpaqueReportID()
			if genErr != nil {
				return
			}
		}
		id = newID
		activeRuntime.reportByPath[pathKey] = id
	}

	activeRuntime.reports[id] = &ReportRecord{
		ID:          id,
		Name:        filepath.Base(absOutput),
		Type:        normalizeReportType(reportType),
		Format:      format,
		DisplayPath: displayPath,
		SizeBytes:   sizeBytes,
		UpdatedAt:   time.Now().UTC(),
		filePath:    absOutput,
	}
}

// lista los reportes vigentes pertenecientes exclusivamente a este espacio de trabajo
func (ctx *RuntimeContext) ListReports() []ReportRecord {
	if ctx == nil {
		return []ReportRecord{}
	}

	reportsBaseAbs, err := filepath.Abs(ctx.ReportsDir)
	if err != nil {
		return []ReportRecord{}
	}

	ctx.reportsMu.RLock()
	records := make([]ReportRecord, 0, len(ctx.reports))
	for _, rec := range ctx.reports {
		if rec == nil || !isWithinDirectory(reportsBaseAbs, rec.filePath) {
			continue
		}
		info, statErr := os.Lstat(rec.filePath)
		if statErr != nil || info.IsDir() || isRestrictedFileMode(info.Mode()) {
			continue
		}
		item := *rec
		item.SizeBytes = info.Size()
		item.filePath = ""
		records = append(records, item)
	}
	ctx.reportsMu.RUnlock()

	sort.Slice(records, func(i, j int) bool {
		if !records[i].UpdatedAt.Equal(records[j].UpdatedAt) {
			return records[i].UpdatedAt.After(records[j].UpdatedAt)
		}
		return records[i].DisplayPath < records[j].DisplayPath
	})

	return records
}

// lee de forma segura un reporte registrado por su identificador opaco dentro del workspace de la sesion
func (ctx *RuntimeContext) ReadReportByID(reportID string) (ReportRecord, []byte, error) {
	if !IsValidReportID(reportID) {
		return ReportRecord{}, nil, ErrInvalidReportID
	}
	if ctx == nil {
		return ReportRecord{}, nil, ErrReportNotFound
	}

	ctx.reportsMu.RLock()
	rec, exists := ctx.reports[reportID]
	var recCopy ReportRecord
	var targetPath string
	if exists && rec != nil {
		recCopy = *rec
		targetPath = rec.filePath
	}
	ctx.reportsMu.RUnlock()

	if !exists || targetPath == "" {
		return ReportRecord{}, nil, ErrReportNotFound
	}

	reportsBaseAbs, err := filepath.Abs(ctx.ReportsDir)
	if err != nil || !isWithinDirectory(reportsBaseAbs, targetPath) {
		return ReportRecord{}, nil, ErrReportNotFound
	}

	info, err := os.Lstat(targetPath)
	if err != nil || info.IsDir() || isRestrictedFileMode(info.Mode()) {
		return ReportRecord{}, nil, ErrReportNotFound
	}

	realBase := reportsBaseAbs
	if resolved, evalErr := filepath.EvalSymlinks(reportsBaseAbs); evalErr == nil {
		realBase = resolved
	}
	realTarget, err := filepath.EvalSymlinks(targetPath)
	if err != nil || !isWithinDirectory(realBase, realTarget) {
		return ReportRecord{}, nil, ErrReportNotFound
	}

	content, err := os.ReadFile(realTarget)
	if err != nil {
		return ReportRecord{}, nil, fmt.Errorf("no se pudo leer el reporte solicitado")
	}

	recCopy.SizeBytes = int64(len(content))
	recCopy.filePath = ""
	return recCopy, content, nil
}
