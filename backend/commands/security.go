package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	ReportsDirectory = "./reports"
	ContentDirectory = "./content"
	maxContentBytes  = 64 * 1024
)

// limpia comillas externas y espacios de una ruta recibida por parametro
func cleanParamPath(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// verifica si la entrada contiene indicadores de ruta absoluta, unidad o traversal
func validateRelativeSegments(raw string, allowSubdirs bool) ([]string, error) {
	cleaned := cleanParamPath(raw)
	if cleaned == "" {
		return nil, fmt.Errorf("la ruta no puede estar vacia")
	}
	if strings.ContainsRune(cleaned, '\x00') {
		return nil, fmt.Errorf("la ruta contiene caracteres nulos no permitidos")
	}
	if filepath.IsAbs(cleaned) || filepath.VolumeName(cleaned) != "" {
		return nil, fmt.Errorf("no se permiten rutas absolutas del servidor")
	}
	if strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "\\") {
		return nil, fmt.Errorf("no se permiten rutas absolutas del servidor")
	}
	// bloquear prefijos tipo unidad de Windows (ej. C:archivo)
	if len(cleaned) >= 2 && cleaned[1] == ':' {
		return nil, fmt.Errorf("no se permiten rutas con unidad del sistema")
	}

	// separar por ambos separadores independientemente del sistema operativo
	normalized := strings.ReplaceAll(cleaned, "\\", "/")
	if !allowSubdirs && strings.Contains(normalized, "/") {
		return nil, fmt.Errorf("solo se permite un nombre de archivo simple sin subdirectorios")
	}

	rawParts := strings.Split(normalized, "/")
	var parts []string
	for _, p := range rawParts {
		if p == "" || p == "." {
			continue
		}
		if p == ".." {
			return nil, fmt.Errorf("path traversal detectado: no se permite '..'")
		}
		parts = append(parts, p)
	}

	if len(parts) == 0 {
		return nil, fmt.Errorf("la ruta no especifica un nombre de archivo valido")
	}

	return parts, nil
}

// indica si el modo de archivo corresponde a un enlace simbolico o punto de reanalisis
func isRestrictedFileMode(mode os.FileMode) bool {
	return mode&(os.ModeSymlink|os.ModeIrregular) != 0
}

// verifica que ningun componente existente sea un enlace simbolico o punto de reanalisis
func checkNoSymlinkOrReparse(baseAbs string, segments []string) error {
	if info, err := os.Lstat(baseAbs); err == nil {
		if isRestrictedFileMode(info.Mode()) {
			return fmt.Errorf("directorio base no autorizado: enlace simbolico o punto de reanalisis")
		}
	}

	current := baseAbs
	for _, seg := range segments {
		current = filepath.Join(current, seg)
		info, err := os.Lstat(current)
		if os.IsNotExist(err) {
			// los segmentos siguientes aun no existen
			break
		}
		if err != nil {
			return fmt.Errorf("error verificando la ruta solicitada")
		}
		if isRestrictedFileMode(info.Mode()) {
			return fmt.Errorf("acceso denegado: no se permiten enlaces simbolicos ni puntos de reanalisis")
		}
	}

	return nil
}

// verifica que target permanezca estrictamente dentro de base
func isWithinDirectory(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	if rel == "." || rel == ".." {
		return false
	}
	if strings.HasPrefix(rel, ".."+string(filepath.Separator)) || strings.HasPrefix(rel, "../") {
		return false
	}
	if filepath.IsAbs(rel) {
		return false
	}
	return true
}

// resuelve una ruta estrictamente contenida en baseDir evitando traversal y symlinks/reparse points
func resolveSafePathInDir(baseDir string, rawPath string, allowSubdirs bool, mustExist bool) (string, string, error) {
	segments, err := validateRelativeSegments(rawPath, allowSubdirs)
	if err != nil {
		return "", "", err
	}

	baseAbs, err := filepath.Abs(baseDir)
	if err != nil {
		return "", "", fmt.Errorf("error resolviendo directorio base del simulador")
	}

	if err := checkNoSymlinkOrReparse(baseAbs, segments); err != nil {
		return "", "", err
	}

	relClean := filepath.Join(segments...)
	candidateAbs := filepath.Join(baseAbs, relClean)
	if !isWithinDirectory(baseAbs, candidateAbs) {
		return "", "", fmt.Errorf("ruta fuera del directorio autorizado")
	}

	// si el directorio base existe, validar resolucion canonica contra enlaces simbolicos
	realBase := baseAbs
	if _, err := os.Stat(baseAbs); err == nil {
		if resolved, evalErr := filepath.EvalSymlinks(baseAbs); evalErr == nil {
			realBase = resolved
		}
	}

	// verificar el ancestro existente mas cercano (o el archivo mismo si existe)
	checkPath := candidateAbs
	for {
		if _, err := os.Lstat(checkPath); err == nil {
			resolved, evalErr := filepath.EvalSymlinks(checkPath)
			if evalErr != nil {
				return "", "", fmt.Errorf("error resolviendo ruta canonica solicitada")
			}
			if resolved != realBase && !isWithinDirectory(realBase, resolved) {
				return "", "", fmt.Errorf("acceso denegado: la ruta resuelve fuera del directorio autorizado")
			}
			break
		}
		parent := filepath.Dir(checkPath)
		if parent == checkPath || parent == baseAbs {
			break
		}
		checkPath = parent
	}

	if mustExist {
		info, err := os.Lstat(candidateAbs)
		if err != nil {
			return "", "", fmt.Errorf("el archivo '%s' no existe en el directorio autorizado", filepath.ToSlash(relClean))
		}
		if isRestrictedFileMode(info.Mode()) {
			return "", "", fmt.Errorf("acceso denegado: no se permiten enlaces simbolicos ni puntos de reanalisis")
		}
		if info.IsDir() {
			return "", "", fmt.Errorf("la ruta '%s' corresponde a un directorio y no a un archivo", filepath.ToSlash(relClean))
		}
	}

	displayRel := filepath.ToSlash(relClean)
	return candidateAbs, displayRel, nil
}

// valida y resuelve un nombre de disco virtual dentro del directorio de discos activo (solo nombre simple .mia)
func resolveSafeDiskPath(diskName string) (string, string, error) {
	cleaned := cleanParamPath(diskName)
	if cleaned == "" {
		return "", "", fmt.Errorf("el nombre del disco es obligatorio")
	}

	// validar que sea un nombre simple antes de agregar sufijo .mia
	segments, err := validateRelativeSegments(cleaned, false)
	if err != nil {
		return "", "", fmt.Errorf("nombre de disco no permitido '%s': %v", diskName, err)
	}

	name := segments[0]
	if !strings.HasSuffix(strings.ToLower(name), ".mia") {
		name += ".mia"
	}

	for _, r := range name {
		valid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-'
		if !valid {
			return "", "", fmt.Errorf("nombre de disco contiene caracteres no permitidos: '%s'", name)
		}
	}

	fullPath, _, err := resolveSafePathInDir(activeDisksDir(), name, false, false)
	if err != nil {
		return "", "", err
	}

	return name, fullPath, nil
}

// valida y resuelve una ruta de reporte dentro del directorio de reportes activo
func resolveSafeReportPath(requestedPath string) (string, string, error) {
	cleaned := cleanParamPath(requestedPath)
	if strings.HasSuffix(strings.ToLower(cleaned), ".mia") {
		return "", "", fmt.Errorf("no se permite escribir reportes con extension de disco virtual (.mia)")
	}
	fullPath, relClean, err := resolveSafePathInDir(activeReportsDir(), cleaned, true, false)
	if err != nil {
		return "", "", err
	}
	return fullPath, filepath.ToSlash(filepath.Join("reports", relClean)), nil
}

// retorna una representacion relativa segura del disco virtual sin exponer rutas internas del servidor
func relativeDiskDisplayPath(diskPath string) string {
	return filepath.ToSlash(filepath.Join(filepath.Clean(DisksDirectory), filepath.Base(diskPath)))
}

// valida y resuelve un archivo de contenido autorizado dentro del directorio de contenido activo para mkfile -cont
func resolveSafeContentPath(requestedPath string) (string, string, error) {
	cleaned := cleanParamPath(requestedPath)
	if strings.HasSuffix(strings.ToLower(cleaned), ".mia") {
		return "", "", fmt.Errorf("no se permite leer archivos de discos virtuales (.mia) mediante -cont")
	}
	fullPath, relClean, err := resolveSafePathInDir(activeContentDir(), cleaned, true, true)
	if err != nil {
		return "", "", err
	}
	return fullPath, filepath.ToSlash(filepath.Join("content", relClean)), nil
}
