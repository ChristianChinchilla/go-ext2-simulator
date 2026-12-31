package main

import (
	"backend/commands"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	envWorkspacesDir              = "WORKSPACES_DIR"
	envMaxActiveSessions          = "MAX_ACTIVE_SESSIONS"
	envMaxDisksPerSession         = "MAX_DISKS_PER_SESSION"
	envMaxWorkspaceStorageBytes   = "MAX_WORKSPACE_STORAGE_BYTES"
	envSessionTTLSeconds          = "SESSION_TTL_SECONDS"
	envSessionCleanupIntervalSecs = "SESSION_CLEANUP_INTERVAL_SECONDS"

	defaultWorkspacesDir            = "./workspaces"
	defaultMaxActiveSessions        = 25
	defaultMaxDisksPerSession       = 5
	defaultMaxWorkspaceStorageBytes = int64(50 * 1024 * 1024) // 50 MB
	defaultSessionTTL               = 30 * time.Minute
	defaultSessionCleanupInterval   = 60 * time.Second

	sessionIDByteLength = 24 // 192 bits de entropia -> 48 caracteres hexadecimales
)

var (
	ErrInvalidSessionID   = errors.New("identificador de sesion invalido")
	ErrSessionNotFound    = errors.New("sesion no encontrada o expirada")
	ErrSessionExpired     = errors.New("la sesion ha expirado")
	ErrMaxSessionsReached = errors.New("se alcanzo el limite maximo de sesiones activas")
)

// configuracion para el administrador de espacios de trabajo
type WorkspaceManagerConfig struct {
	BaseDir            string
	MaxActiveSessions  int
	MaxDisksPerSession int
	MaxStorageBytes    int64
	SessionTTL         time.Duration
	CleanupInterval    time.Duration
	Now                func() time.Time
}

// metadatos seguros expuestos a la API sin rutas internas del servidor
type SessionMetadata struct {
	SessionID        string `json:"sessionId"`
	ExpiresInSeconds int64  `json:"expiresInSeconds"`
	MaxDisks         int    `json:"maxDisks"`
	MaxStorageBytes  int64  `json:"maxStorageBytes"`
}

// espacio de trabajo aislado perteneciente a una sesion HTTP
type SessionWorkspace struct {
	ID            string
	RootDir       string
	DisksDir      string
	ReportsDir    string
	ContentDir    string
	CreatedAt     time.Time
	LastActivity  time.Time
	ActiveOps     int
	PendingDelete bool
	Deleted       bool
	Runtime       *commands.RuntimeContext
}

// administra la creacion, aislamiento, limites y expiracion de sesiones
type WorkspaceManager struct {
	mu                 sync.Mutex
	baseDir            string
	maxActiveSessions  int
	maxDisksPerSession int
	maxStorageBytes    int64
	sessionTTL         time.Duration
	cleanupInterval    time.Duration
	now                func() time.Time
	sessions           map[string]*SessionWorkspace
}

// construye la configuracion leyendo variables de entorno con valores predeterminados seguros
func loadWorkspaceManagerConfigFromEnv() WorkspaceManagerConfig {
	cfg := WorkspaceManagerConfig{
		BaseDir:            defaultWorkspacesDir,
		MaxActiveSessions:  defaultMaxActiveSessions,
		MaxDisksPerSession: defaultMaxDisksPerSession,
		MaxStorageBytes:    defaultMaxWorkspaceStorageBytes,
		SessionTTL:         defaultSessionTTL,
		CleanupInterval:    defaultSessionCleanupInterval,
		Now:                time.Now,
	}

	if v := strings.TrimSpace(os.Getenv(envWorkspacesDir)); v != "" {
		cfg.BaseDir = v
	}
	if v := parsePositiveIntEnv(envMaxActiveSessions); v > 0 {
		cfg.MaxActiveSessions = v
	}
	if v := parsePositiveIntEnv(envMaxDisksPerSession); v > 0 {
		cfg.MaxDisksPerSession = v
	}
	if v := parsePositiveInt64Env(envMaxWorkspaceStorageBytes); v > 0 {
		cfg.MaxStorageBytes = v
	}
	if v := parsePositiveIntEnv(envSessionTTLSeconds); v > 0 {
		cfg.SessionTTL = time.Duration(v) * time.Second
	}
	if v := parsePositiveIntEnv(envSessionCleanupIntervalSecs); v > 0 {
		cfg.CleanupInterval = time.Duration(v) * time.Second
	}

	return cfg
}

func parsePositiveIntEnv(key string) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val <= 0 {
		return 0
	}
	return val
}

func parsePositiveInt64Env(key string) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0
	}
	val, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || val <= 0 {
		return 0
	}
	return val
}

// crea un administrador de espacios de trabajo validando y preparando su directorio base
func NewWorkspaceManager(cfg WorkspaceManagerConfig) (*WorkspaceManager, error) {
	if strings.TrimSpace(cfg.BaseDir) == "" {
		cfg.BaseDir = defaultWorkspacesDir
	}
	if cfg.MaxActiveSessions <= 0 {
		cfg.MaxActiveSessions = defaultMaxActiveSessions
	}
	if cfg.MaxDisksPerSession <= 0 {
		cfg.MaxDisksPerSession = defaultMaxDisksPerSession
	}
	if cfg.MaxStorageBytes <= 0 {
		cfg.MaxStorageBytes = defaultMaxWorkspaceStorageBytes
	}
	if cfg.SessionTTL <= 0 {
		cfg.SessionTTL = defaultSessionTTL
	}
	if cfg.CleanupInterval <= 0 {
		cfg.CleanupInterval = defaultSessionCleanupInterval
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	baseAbs, err := filepath.Abs(cfg.BaseDir)
	if err != nil {
		return nil, fmt.Errorf("no se pudo resolver el directorio base de espacios de trabajo")
	}
	if err := os.MkdirAll(baseAbs, 0750); err != nil {
		return nil, fmt.Errorf("no se pudo crear el directorio base de espacios de trabajo")
	}

	return &WorkspaceManager{
		baseDir:            baseAbs,
		maxActiveSessions:  cfg.MaxActiveSessions,
		maxDisksPerSession: cfg.MaxDisksPerSession,
		maxStorageBytes:    cfg.MaxStorageBytes,
		sessionTTL:         cfg.SessionTTL,
		cleanupInterval:    cfg.CleanupInterval,
		now:                cfg.Now,
		sessions:           make(map[string]*SessionWorkspace),
	}, nil
}

// genera un identificador criptograficamente seguro de 48 caracteres hexadecimales
func generateSecureSessionID() (string, error) {
	buf := make([]byte, sessionIDByteLength)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("error generando identificador de sesion seguro")
	}
	return hex.EncodeToString(buf), nil
}

// valida estrictamente que el identificador sea hexadecimal en minusculas y de longitud exacta
func isValidSessionID(id string) bool {
	if len(id) != sessionIDByteLength*2 {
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

func isWorkspaceSubdir(baseAbs, target string) bool {
	rel, err := filepath.Rel(baseAbs, target)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	if strings.HasPrefix(rel, ".."+string(filepath.Separator)) || strings.HasPrefix(rel, "../") {
		return false
	}
	return true
}

func (m *WorkspaceManager) safeRemoveWorkspaceDir(dir string) {
	if dir == "" || !isWorkspaceSubdir(m.baseDir, dir) {
		return
	}
	_ = os.RemoveAll(dir)
}

func (m *WorkspaceManager) BaseDir() string {
	return m.baseDir
}

func (m *WorkspaceManager) isExpiredLocked(ws *SessionWorkspace, now time.Time) bool {
	return now.Sub(ws.LastActivity) > m.sessionTTL
}

// limpia sesiones expiradas que no tengan operaciones activas en curso
func (m *WorkspaceManager) CleanupExpired() int {
	var dirsToRemove []string

	m.mu.Lock()
	now := m.now()
	for id, ws := range m.sessions {
		if ws.ActiveOps > 0 {
			// nunca eliminar un espacio de trabajo mientras existan operaciones activas
			continue
		}
		if ws.PendingDelete || m.isExpiredLocked(ws, now) {
			ws.Deleted = true
			delete(m.sessions, id)
			dirsToRemove = append(dirsToRemove, ws.RootDir)
		}
	}
	m.mu.Unlock()

	for _, dir := range dirsToRemove {
		m.safeRemoveWorkspaceDir(dir)
	}

	return len(dirsToRemove)
}

// inicia la limpieza periodica en segundo plano hasta que stopCh sea cerrado
func (m *WorkspaceManager) StartReaper(stopCh <-chan struct{}) {
	ticker := time.NewTicker(m.cleanupInterval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				m.CleanupExpired()
			case <-stopCh:
				return
			}
		}
	}()
}

// crea una nueva sesion con identificador seguro y directorios aislados
func (m *WorkspaceManager) CreateSession() (*SessionMetadata, error) {
	// recuperar cupo de sesiones expiradas inactivas antes de evaluar el limite
	m.CleanupExpired()

	m.mu.Lock()
	if len(m.sessions) >= m.maxActiveSessions {
		m.mu.Unlock()
		return nil, ErrMaxSessionsReached
	}

	var id string
	for attempts := 0; attempts < 5; attempts++ {
		candidate, err := generateSecureSessionID()
		if err != nil {
			m.mu.Unlock()
			return nil, err
		}
		if _, exists := m.sessions[candidate]; !exists {
			id = candidate
			break
		}
	}
	if id == "" {
		m.mu.Unlock()
		return nil, fmt.Errorf("no se pudo asignar un identificador de sesion unico")
	}

	rootDir := filepath.Join(m.baseDir, id)
	if !isWorkspaceSubdir(m.baseDir, rootDir) {
		m.mu.Unlock()
		return nil, ErrInvalidSessionID
	}

	disksDir := filepath.Join(rootDir, "disks")
	reportsDir := filepath.Join(rootDir, "reports")
	contentDir := filepath.Join(rootDir, "content")

	for _, dir := range []string{disksDir, reportsDir, contentDir} {
		if err := os.MkdirAll(dir, 0750); err != nil {
			m.mu.Unlock()
			m.safeRemoveWorkspaceDir(rootDir)
			return nil, fmt.Errorf("no se pudo crear el espacio de trabajo de la sesion")
		}
	}

	now := m.now()
	limits := commands.WorkspaceLimits{
		MaxDisks:        m.maxDisksPerSession,
		MaxStorageBytes: m.maxStorageBytes,
	}
	ws := &SessionWorkspace{
		ID:           id,
		RootDir:      rootDir,
		DisksDir:     disksDir,
		ReportsDir:   reportsDir,
		ContentDir:   contentDir,
		CreatedAt:    now,
		LastActivity: now,
		Runtime:      commands.NewRuntimeContext(disksDir, reportsDir, contentDir, limits),
	}
	m.sessions[id] = ws
	meta := m.metadataLocked(ws, now)
	m.mu.Unlock()

	return meta, nil
}

func (m *WorkspaceManager) metadataLocked(ws *SessionWorkspace, now time.Time) *SessionMetadata {
	remaining := m.sessionTTL - now.Sub(ws.LastActivity)
	if remaining < 0 {
		remaining = 0
	}
	return &SessionMetadata{
		SessionID:        ws.ID,
		ExpiresInSeconds: int64(remaining.Seconds()),
		MaxDisks:         m.maxDisksPerSession,
		MaxStorageBytes:  m.maxStorageBytes,
	}
}

// consulta metadatos seguros de una sesion existente y vigente
func (m *WorkspaceManager) GetSessionMetadata(sessionID string) (*SessionMetadata, error) {
	if !isValidSessionID(sessionID) {
		return nil, ErrInvalidSessionID
	}

	var expiredDir string
	m.mu.Lock()
	ws, exists := m.sessions[sessionID]
	if !exists || ws.Deleted || ws.PendingDelete {
		m.mu.Unlock()
		return nil, ErrSessionNotFound
	}

	now := m.now()
	if m.isExpiredLocked(ws, now) {
		if ws.ActiveOps == 0 {
			ws.Deleted = true
			delete(m.sessions, sessionID)
			expiredDir = ws.RootDir
		}
		m.mu.Unlock()
		if expiredDir != "" {
			m.safeRemoveWorkspaceDir(expiredDir)
		}
		return nil, ErrSessionExpired
	}

	meta := m.metadataLocked(ws, now)
	m.mu.Unlock()
	return meta, nil
}

// adquiere un prestamo seguro sobre la sesion incrementando ActiveOps para impedir su eliminacion durante la operacion
func (m *WorkspaceManager) AcquireSession(sessionID string) (*SessionWorkspace, func(), error) {
	if !isValidSessionID(sessionID) {
		return nil, nil, ErrInvalidSessionID
	}

	var expiredDir string
	m.mu.Lock()
	ws, exists := m.sessions[sessionID]
	if !exists || ws.Deleted || ws.PendingDelete {
		m.mu.Unlock()
		return nil, nil, ErrSessionNotFound
	}

	now := m.now()
	if m.isExpiredLocked(ws, now) {
		if ws.ActiveOps == 0 {
			ws.Deleted = true
			delete(m.sessions, sessionID)
			expiredDir = ws.RootDir
		}
		m.mu.Unlock()
		if expiredDir != "" {
			m.safeRemoveWorkspaceDir(expiredDir)
		}
		return nil, nil, ErrSessionExpired
	}

	ws.ActiveOps++
	ws.LastActivity = now
	m.mu.Unlock()

	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() {
			var dirToDelete string
			m.mu.Lock()
			ws.ActiveOps--
			ws.LastActivity = m.now()
			if ws.PendingDelete && ws.ActiveOps == 0 && !ws.Deleted {
				ws.Deleted = true
				delete(m.sessions, ws.ID)
				dirToDelete = ws.RootDir
			}
			m.mu.Unlock()

			if dirToDelete != "" {
				m.safeRemoveWorkspaceDir(dirToDelete)
			}
		})
	}

	return ws, release, nil
}

// elimina una sesion de forma segura; si tiene operaciones activas difiere la eliminacion hasta finalizar
func (m *WorkspaceManager) DeleteSession(sessionID string) error {
	if !isValidSessionID(sessionID) {
		return ErrInvalidSessionID
	}

	var dirToDelete string
	m.mu.Lock()
	ws, exists := m.sessions[sessionID]
	if !exists || ws.Deleted {
		m.mu.Unlock()
		return ErrSessionNotFound
	}

	ws.PendingDelete = true
	if ws.ActiveOps == 0 {
		ws.Deleted = true
		delete(m.sessions, sessionID)
		dirToDelete = ws.RootDir
	}
	m.mu.Unlock()

	if dirToDelete != "" {
		m.safeRemoveWorkspaceDir(dirToDelete)
	}
	return nil
}

// retorna el numero de sesiones registradas actualmente
func (m *WorkspaceManager) ActiveSessionCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// retorna la ruta fisica de un workspace (uso interno para pruebas y saneamiento)
func (m *WorkspaceManager) workspaceRootDir(sessionID string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ws, ok := m.sessions[sessionID]
	if !ok {
		return "", false
	}
	return ws.RootDir, true
}

// elimina todos los espacios de trabajo sin operaciones activas (util en cierre y pruebas)
func (m *WorkspaceManager) CloseAll() {
	var dirs []string
	m.mu.Lock()
	for id, ws := range m.sessions {
		ws.PendingDelete = true
		if ws.ActiveOps == 0 {
			ws.Deleted = true
			delete(m.sessions, id)
			dirs = append(dirs, ws.RootDir)
		}
	}
	m.mu.Unlock()

	for _, dir := range dirs {
		m.safeRemoveWorkspaceDir(dir)
	}
}
