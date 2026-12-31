package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTMLReportsEscapeXSSPayloadsAndPreserveAllTenReports(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)
	resetGlobalStateForTest()
	t.Cleanup(resetGlobalStateForTest)

	var buf bytes.Buffer
	if err := RunMkdisk(&buf, 5, "M", "FF"); err != nil {
		t.Fatalf("mkdisk fallo: %v", err)
	}

	// crear particiones con nombres que incluyen payloads XSS validos en longitud (<=16 bytes)
	xssPartName := `<img src=x>`
	xssLogicalName := `<svg/onload>`
	if err := RunFdisk(&buf, 2, "M", "VDIC-A", "P", "FF", xssPartName); err != nil {
		t.Fatalf("fdisk primaria XSS fallo: %v", err)
	}
	if err := RunFdisk(&buf, 1, "M", "VDIC-A", "E", "FF", "Ext1"); err != nil {
		t.Fatalf("fdisk extendida fallo: %v", err)
	}
	if err := RunFdisk(&buf, 200, "K", "VDIC-A", "L", "FF", xssLogicalName); err != nil {
		t.Fatalf("fdisk logica XSS fallo: %v", err)
	}

	if err := RunMount(&buf, "VDIC-A", xssPartName); err != nil {
		t.Fatalf("mount fallo: %v", err)
	}
	partID := mountedPartitions[0].ID

	if err := RunMkfs(&buf, partID, "full"); err != nil {
		t.Fatalf("mkfs fallo: %v", err)
	}
	if err := RunLogin(&buf, "root", "123", partID); err != nil {
		t.Fatalf("login fallo: %v", err)
	}

	// crear archivo autorizado en ./content con payload XSS para inyectarlo en bloques/arbol
	if err := os.MkdirAll(ContentDirectory, 0755); err != nil {
		t.Fatalf("error creando ./content: %v", err)
	}
	xssPayload := `<script>alert("xss")</script><img src=x onerror=alert(1)>`
	if err := os.WriteFile(filepath.Join(ContentDirectory, "payload.txt"), []byte(xssPayload), 0644); err != nil {
		t.Fatalf("error escribiendo payload.txt: %v", err)
	}

	// crear carpeta y archivo con payload en nombre y contenido (<=12 chars por nombre)
	if err := RunMkdir(&buf, `/<b id="x">`, false); err != nil {
		t.Fatalf("mkdir con payload XSS fallo: %v", err)
	}
	if err := RunMkfile(&buf, `/<b id="x">/xss.txt`, false, 0, "payload.txt", MkfileOptions{Interactive: false}); err != nil {
		t.Fatalf("mkfile con payload XSS fallo: %v", err)
	}

	// generar los 10 reportes soportados dentro de ./reports
	reports := []struct {
		name       string
		file       string
		pathFileLs string
		isHTML     bool
	}{
		{"mbr", "mbr.html", "", true},
		{"disk", "disk.html", "", true},
		{"inode", "inode.html", "", true},
		{"block", "block.html", "", true},
		{"tree", "tree.html", "", true},
		{"sb", "sb.html", "", true},
		{"ls", "ls_root.html", "/", true},
		{"ls", "ls_xss.html", `/<script>alert("ls")</script>`, true},
		{"bm_inode", "bm_inode.txt", "", false},
		{"bm_block", "bm_block.txt", "", false},
		{"file", "file.txt", `/<b id="x">/xss.txt`, false},
	}

	for _, rep := range reports {
		buf.Reset()
		if err := RunRep(&buf, rep.name, rep.file, partID, rep.pathFileLs); err != nil {
			t.Fatalf("rep %s (%s) fallo: %v", rep.name, rep.file, err)
		}

		fullPath := filepath.Join(ReportsDirectory, rep.file)
		raw, err := os.ReadFile(fullPath)
		if err != nil {
			t.Fatalf("no se pudo leer reporte generado %s: %v", fullPath, err)
		}
		if len(raw) == 0 {
			t.Fatalf("reporte generado %s esta vacio", fullPath)
		}

		if rep.isHTML {
			htmlStr := string(raw)
			// ningun payload XSS crudo debe aparecer sin escapar en el HTML
			forbiddenRaw := []string{
				`<script>alert("xss")</script>`,
				`<script>alert("ls")</script>`,
				`<img src=x onerror=alert(1)>`,
				`<img src=x>`,
				`<svg/onload>`,
				`<b id="x">`,
			}
			for _, bad := range forbiddenRaw {
				if strings.Contains(htmlStr, bad) {
					t.Errorf("reporte %s contiene payload XSS sin escapar: %q", rep.file, bad)
				}
			}

			// no debe exponer la ruta absoluta interna del host
			if strings.Contains(htmlStr, workDir) {
				t.Errorf("reporte %s expone la ruta interna del servidor %q", rep.file, workDir)
			}
		}
	}

	// confirmar que el contenido escapado si se renderiza de forma segura en block.html y mbr.html
	blockHTML, _ := os.ReadFile(filepath.Join(ReportsDirectory, "block.html"))
	if !strings.Contains(string(blockHTML), `&lt;script&gt;alert(&#34;xss&#34;)&lt;/script&gt;`) {
		t.Fatalf("block.html debe contener el payload escapado de forma segura")
	}

	mbrHTML, _ := os.ReadFile(filepath.Join(ReportsDirectory, "mbr.html"))
	if !strings.Contains(string(mbrHTML), `&lt;img src=x&gt;`) || !strings.Contains(string(mbrHTML), `&lt;svg/onload&gt;`) {
		t.Fatalf("mbr.html debe contener los nombres de particion escapados de forma segura")
	}
}
