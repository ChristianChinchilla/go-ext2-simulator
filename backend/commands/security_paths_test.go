package commands

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSecurityDiskPathsRejectTraversalAndAbsolutePaths(t *testing.T) {
	t.Chdir(t.TempDir())
	resetGlobalStateForTest()
	t.Cleanup(resetGlobalStateForTest)

	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "host.mia")
	if err := os.WriteFile(outsideFile, []byte("no tocar"), 0644); err != nil {
		t.Fatalf("error preparando archivo externo temporal: %v", err)
	}

	maliciousNames := []string{
		"../outside.mia",
		`..\..\outside.mia`,
		"sub/VDIC-A.mia",
		`sub\VDIC-A.mia`,
		"/etc/passwd",
		`C:\Windows\win.ini`,
		outsideFile,
		"disk\x00.mia",
		"..",
	}

	var buf bytes.Buffer
	for _, bad := range maliciousNames {
		if err := RunFdisk(&buf, 1, "M", bad, "P", "FF", "P1"); err == nil {
			t.Errorf("fdisk debio rechazar diskName peligroso %q", bad)
		}
		if err := RunRmdisk(&buf, bad); err == nil {
			t.Errorf("rmdisk debio rechazar diskName peligroso %q", bad)
		}
		if err := RunMount(&buf, bad, "P1"); err == nil {
			t.Errorf("mount debio rechazar diskName peligroso %q", bad)
		}
	}

	// confirmar que el archivo temporal externo nunca fue eliminado ni alterado
	got, err := os.ReadFile(outsideFile)
	if err != nil || string(got) != "no tocar" {
		t.Fatalf("archivo externo fue afectado: err=%v contenido=%q", err, string(got))
	}
}

func TestSecurityMkfileContBlocksLFIAndAllowsAuthorizedContent(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	// crear archivo sensible fuera del workspace actual (en otro directorio temporal)
	outsideDir := t.TempDir()
	secretFile := filepath.Join(outsideDir, "secreto.txt")
	if err := os.WriteFile(secretFile, []byte("CONTENIDO_PRIVADO_DEL_SERVIDOR"), 0644); err != nil {
		t.Fatalf("error creando archivo secreto temporal: %v", err)
	}

	// crear tambien un archivo fuera de ./content dentro del workspace
	if err := os.WriteFile("local_privado.txt", []byte("PRIVADO"), 0644); err != nil {
		t.Fatalf("error creando archivo local: %v", err)
	}

	// intentos de LFI por ruta absoluta, traversal y acceso a discos virtuales
	lfiCases := []string{
		secretFile,
		"../local_privado.txt",
		`..\disks\VDIC-A.mia`,
		"../disks/VDIC-A.mia",
		"/etc/passwd",
		`C:\Windows\win.ini`,
	}

	var buf bytes.Buffer
	for i, badCont := range lfiCases {
		err := RunMkfile(&buf, "/intento.txt", false, 0, badCont, MkfileOptions{Interactive: false})
		if err == nil {
			t.Errorf("caso %d: mkfile -cont=%q debio ser rechazado por seguridad", i, badCont)
		}
	}

	// archivo autorizado dentro de ./content debe leerse correctamente
	if err := os.MkdirAll(ContentDirectory, 0755); err != nil {
		t.Fatalf("error creando directorio autorizado content: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ContentDirectory, "autorizado.txt"), []byte("HOLA_EXTREAMFS"), 0644); err != nil {
		t.Fatalf("error escribiendo archivo autorizado: %v", err)
	}

	if err := RunMkfile(&buf, "/ok.txt", false, 0, "autorizado.txt", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("mkfile con archivo dentro de ./content debio funcionar: %v", err)
	}

	if got := readVirtualFileForTest(t, partitionID, "/ok.txt"); got != "HOLA_EXTREAMFS" {
		t.Fatalf("contenido leido desde ./content incorrecto: %q", got)
	}
}

func TestSecurityRepPathBlocksArbitraryWriteAndAllowsReportsDir(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	outsideDir := t.TempDir()
	outsideTarget := filepath.Join(outsideDir, "escape.html")

	badPaths := []string{
		outsideTarget,
		"../escape.html",
		`..\..\escape.html`,
		"/tmp/escape.html",
		`C:\Temp\escape.html`,
		"../disks/VDIC-A.mia",
		"falso.mia",
	}

	var buf bytes.Buffer
	for _, bad := range badPaths {
		if err := RunRep(&buf, "sb", bad, partitionID, ""); err == nil {
			t.Errorf("rep debio rechazar ruta no autorizada %q", bad)
		}
	}

	if _, err := os.Stat(outsideTarget); !os.IsNotExist(err) {
		t.Fatalf("rep escribio un archivo fuera del directorio autorizado: %s", outsideTarget)
	}

	// ruta relativa valida dentro de ./reports con subdirectorio
	buf.Reset()
	if err := RunRep(&buf, "sb", "auditoria/sb.html", partitionID, ""); err != nil {
		t.Fatalf("rep con ruta relativa valida fallo: %v", err)
	}

	expectedPath := filepath.Join(ReportsDirectory, "auditoria", "sb.html")
	if _, err := os.Stat(expectedPath); err != nil {
		t.Fatalf("no se creo el reporte en el directorio autorizado %s: %v", expectedPath, err)
	}

	// verificar que la salida no expone rutas internas absolutas del host (file://...)
	if strings.Contains(buf.String(), "file://") {
		t.Fatalf("la salida de rep no debe exponer rutas absolutas internas file://: %q", buf.String())
	}
}

func TestSecurityRejectsSymlinksAndReparsePoints(t *testing.T) {
	partitionID := setupFormattedEXT2Disk(t)

	outsideDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(outsideDir, "fuera.txt"), []byte("EXTERNO"), 0644); err != nil {
		t.Fatalf("error creando archivo externo: %v", err)
	}

	if err := os.MkdirAll(ContentDirectory, 0755); err != nil {
		t.Fatalf("error creando ./content: %v", err)
	}
	if err := os.MkdirAll(ReportsDirectory, 0755); err != nil {
		t.Fatalf("error creando ./reports: %v", err)
	}

	contentLink, err := filepath.Abs(filepath.Join(ContentDirectory, "enlace"))
	if err != nil {
		t.Fatalf("error resolviendo ruta de enlace content: %v", err)
	}
	reportLink, err := filepath.Abs(filepath.Join(ReportsDirectory, "enlace"))
	if err != nil {
		t.Fatalf("error resolviendo ruta de enlace reports: %v", err)
	}

	createLink := func(linkPath, target string) error {
		if err := os.Symlink(target, linkPath); err == nil {
			return nil
		}
		if runtime.GOOS == "windows" {
			// en Windows sin privilegios de administrador, mklink /J crea un punto de reanalisis real (NTFS junction)
			cmd := exec.Command("cmd", "/c", "mklink", "/J", linkPath, target)
			if _, err := cmd.CombinedOutput(); err == nil {
				return nil
			}
		}
		return os.ErrPermission
	}

	if err := createLink(contentLink, outsideDir); err != nil {
		t.Skipf("el entorno no permite crear enlaces simbolicos ni junctions de prueba: %v", err)
	}
	if err := createLink(reportLink, outsideDir); err != nil {
		t.Skipf("el entorno no permite crear enlace de prueba en reports: %v", err)
	}

	var buf bytes.Buffer
	if err := RunMkfile(&buf, "/desde_link.txt", false, 0, "enlace/fuera.txt", MkfileOptions{Interactive: false}); err == nil {
		t.Fatalf("mkfile -cont debio rechazar lectura a traves de enlace simbolico / punto de reanalisis")
	}

	if err := RunRep(&buf, "sb", "enlace/escape.html", partitionID, ""); err == nil {
		t.Fatalf("rep debio rechazar escritura a traves de enlace simbolico / punto de reanalisis")
	}

	if _, err := os.Stat(filepath.Join(outsideDir, "escape.html")); !os.IsNotExist(err) {
		t.Fatalf("se escribio un archivo fuera del directorio mediante enlace / punto de reanalisis")
	}
}

func TestSecurityModeDetectsSymlinkAndReparseBits(t *testing.T) {
	if !isRestrictedFileMode(os.ModeSymlink) {
		t.Fatalf("os.ModeSymlink debe ser detectado como modo restringido")
	}
	if !isRestrictedFileMode(os.ModeIrregular) {
		t.Fatalf("os.ModeIrregular debe ser detectado como modo restringido")
	}
	if isRestrictedFileMode(0644) {
		t.Fatalf("un archivo regular 0644 no debe ser bloqueado")
	}
}
