package main

import (
	"backend/commands"
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	envAllowedOrigins          = "ALLOWED_ORIGINS"
	envMaxRequestBodyBytes     = "MAX_REQUEST_BODY_BYTES"
	defaultMaxRequestBodyBytes = int64(64 * 1024)
	maxAllowedRequestBodyBytes = int64(1024 * 1024)
)

var (
	defaultAllowedOrigins = []string{
		"http://localhost:5173",
		"http://127.0.0.1:5173",
		"http://localhost:3000",
		"http://127.0.0.1:3000",
	}
	sensitivePassFlagPattern = regexp.MustCompile(`(?i)(--?pass(?:\s*=\s*|\s+))("[^"]*"|'[^']*'|\S+)`)
)

// estructuras para la API HTTP
type CommandRequest struct {
	Command string `json:"command"`
}

type CommandResponse struct {
	Success bool   `json:"success"`
	Output  string `json:"output"`
	Error   string `json:"error,omitempty"`
}

func main() {
	//flag para determinar si ejecutar en modo servidor HTTP o CLI
	serverMode := flag.Bool("server", false, "Ejecutar en modo servidor HTTP")
	port := flag.String("port", "8080", "Puerto para el servidor HTTP")
	flag.Parse()

	if *serverMode {
		startHTTPServer(*port)
	} else {
		startCLI()
	}
}

// construye el multiplexor HTTP para la API local
func newHTTPMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/execute", corsMiddleware(executeCommandHandler))
	mux.HandleFunc("/health", corsMiddleware(healthHandler))
	return mux
}

// servidor HTTP para el frontend (vinculado exclusivamente a localhost)
func startHTTPServer(port string) {
	addr := "127.0.0.1:" + port
	server := &http.Server{
		Addr:              addr,
		Handler:           newHTTPMux(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	fmt.Printf("Servidor ExtreamFS iniciado en http://localhost:%s\n", port)
	fmt.Printf("Origenes CORS permitidos: %s\n", strings.Join(getAllowedOrigins(), ", "))
	fmt.Println("Esperando comandos desde el frontend...")

	log.Fatal(server.ListenAndServe())
}

// obtiene la lista de origenes permitidos desde ALLOWED_ORIGINS o usa localhost por defecto
func getAllowedOrigins() []string {
	raw := strings.TrimSpace(os.Getenv(envAllowedOrigins))
	if raw == "" {
		result := make([]string, len(defaultAllowedOrigins))
		copy(result, defaultAllowedOrigins)
		return result
	}

	parts := strings.Split(raw, ",")
	var allowed []string
	for _, item := range parts {
		origin := strings.TrimRight(strings.TrimSpace(item), "/")
		if origin == "" || origin == "*" {
			continue
		}
		allowed = append(allowed, origin)
	}

	if len(allowed) == 0 {
		result := make([]string, len(defaultAllowedOrigins))
		copy(result, defaultAllowedOrigins)
		return result
	}

	return allowed
}

// verifica si un origen esta incluido en la lista blanca de CORS
func isOriginAllowed(origin string, allowed []string) bool {
	normalized := strings.TrimRight(strings.TrimSpace(origin), "/")
	if normalized == "" {
		return false
	}
	for _, candidate := range allowed {
		if strings.EqualFold(normalized, strings.TrimRight(strings.TrimSpace(candidate), "/")) {
			return true
		}
	}
	return false
}

// obtiene el tamano maximo permitido para peticiones HTTP desde entorno o usa el valor por defecto
func getMaxRequestBodyBytes() int64 {
	raw := strings.TrimSpace(os.Getenv(envMaxRequestBodyBytes))
	if raw == "" {
		return defaultMaxRequestBodyBytes
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed <= 0 || parsed > maxAllowedRequestBodyBytes {
		return defaultMaxRequestBodyBytes
	}
	return parsed
}

// sanitiza rutas internas del servidor y parametros de contrasena antes de devolver texto HTTP
func sanitizeHTTPText(text string) string {
	if text == "" {
		return ""
	}

	sanitized := sensitivePassFlagPattern.ReplaceAllString(text, "${1}[REDACTED]")

	if wd, err := os.Getwd(); err == nil && wd != "" {
		candidates := []string{wd, filepath.ToSlash(wd)}
		if resolved, evalErr := filepath.EvalSymlinks(wd); evalErr == nil && resolved != "" && resolved != wd {
			candidates = append(candidates, resolved, filepath.ToSlash(resolved))
		}
		for _, base := range candidates {
			sanitized = strings.ReplaceAll(sanitized, base+string(filepath.Separator), "")
			sanitized = strings.ReplaceAll(sanitized, base+"/", "")
			sanitized = strings.ReplaceAll(sanitized, base, ".")
		}
	}

	return sanitized
}

// middleware de seguridad HTTP y CORS basado en lista blanca configurable por entorno
func corsMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Add("Vary", "Origin")

		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" {
			if !isOriginAllowed(origin, getAllowedOrigins()) {
				sendJSONResponse(w, CommandResponse{
					Success: false,
					Error:   "origen no permitido por politica CORS",
				}, http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next(w, r)
	}
}

// handler para ejecutar comandos
func executeCommandHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response := CommandResponse{
			Success: false,
			Error:   "metodo no permitido",
		}
		sendJSONResponse(w, response, http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, getMaxRequestBodyBytes())
	defer r.Body.Close()

	var req CommandRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			response := CommandResponse{
				Success: false,
				Error:   "el tamano de la peticion excede el limite permitido",
			}
			sendJSONResponse(w, response, http.StatusRequestEntityTooLarge)
			return
		}

		response := CommandResponse{
			Success: false,
			Error:   "cuerpo JSON invalido",
		}
		sendJSONResponse(w, response, http.StatusBadRequest)
		return
	}

	//capturar la salida del comando mediante io.Writer
	output, err := executeCommandFromHTTP(req.Command)
	safeOutput := sanitizeHTTPText(output)

	if err != nil {
		response := CommandResponse{
			Success: false,
			Output:  safeOutput,
			Error:   sanitizeHTTPText(err.Error()),
		}
		sendJSONResponse(w, response, http.StatusOK)
	} else {
		response := CommandResponse{
			Success: true,
			Output:  safeOutput,
		}
		sendJSONResponse(w, response, http.StatusOK)
	}
}

// handler para health check
func healthHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		sendJSONResponse(w, CommandResponse{
			Success: false,
			Error:   "metodo no permitido",
		}, http.StatusMethodNotAllowed)
		return
	}

	response := map[string]string{
		"status":  "ok",
		"message": "Backend ExtreamFS funcionando correctamente",
		"version": "2.0",
	}
	sendJSONResponse(w, response, http.StatusOK)
}

// enviar respuesta JSON
func sendJSONResponse(w http.ResponseWriter, data interface{}, statusCode int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(data)
}

// verifica si una linea es un comentario
func isComment(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "#")
}

// elimina comentarios inline de una linea
func removeInlineComment(line string) string {
	inQuotes := false
	quoteChar := byte(0)

	for i := 0; i < len(line); i++ {
		char := line[i]

		if !inQuotes {
			switch char {
			case '"', '\'':
				inQuotes = true
				quoteChar = char
			case '#':
				return strings.TrimSpace(line[:i])
			}
		} else {
			if char == quoteChar {
				inQuotes = false
				quoteChar = 0
			}
		}
	}

	return line
}

// ejecutar comando desde HTTP capturando salida mediante io.Writer sin redirigir os.Stdout
func executeCommandFromHTTP(commandLine string) (string, error) {
	if isComment(commandLine) {
		return "Comentario ignorado\n", nil
	}

	cleanLine := removeInlineComment(commandLine)
	if strings.TrimSpace(cleanLine) == "" {
		return "", fmt.Errorf("comando vacio")
	}

	var out bytes.Buffer

	parts := parseArguments(cleanLine)
	if len(parts) == 0 {
		return "", fmt.Errorf("comando vacio")
	}

	command := strings.ToLower(parts[0])
	args := parts[1:]

	err := executeCommand(&out, command, args, cleanLine, false)
	return out.String(), err
}

// funcion para ejecutar comandos escribiendo su salida en el io.Writer indicado
func executeCommand(w io.Writer, command string, args []string, fullLine string, interactive bool) error {
	switch command {
	case "mkdisk":
		mkdiskCmd := flag.NewFlagSet("mkdisk", flag.ContinueOnError)
		mkdiskCmd.SetOutput(io.Discard)
		size := mkdiskCmd.Int("size", 0, "Tamano del disco")
		unit := mkdiskCmd.String("unit", "m", "Unidad del tamano (K o M).")
		fit := mkdiskCmd.String("fit", "ff", "Tipo de ajuste (BF, FF, WF).")

		if err := mkdiskCmd.Parse(args); err != nil {
			return err
		}

		if *size <= 0 {
			return fmt.Errorf("el parametro -size es obligatorio y debe ser positivo")
		}

		return commands.RunMkdisk(w, *size, *unit, *fit)

	case "rmdisk":
		rmdiskCmd := flag.NewFlagSet("rmdisk", flag.ContinueOnError)
		rmdiskCmd.SetOutput(io.Discard)
		diskName := rmdiskCmd.String("diskName", "", "Nombre del disco a eliminar")
		if err := rmdiskCmd.Parse(args); err != nil {
			return err
		}
		if *diskName == "" {
			return fmt.Errorf("el parametro -diskName es obligatorio para rmdisk")
		}

		return commands.RunRmdisk(w, *diskName)

	case "fdisk":
		fdiskCmd := flag.NewFlagSet("fdisk", flag.ContinueOnError)
		fdiskCmd.SetOutput(io.Discard)
		size := fdiskCmd.Int64("size", 0, "Tamano de la particion")
		unit := fdiskCmd.String("unit", "m", "Unidad del tamano (K o M).")
		diskName := fdiskCmd.String("diskName", "", "Nombre del disco donde se encuentra la particion.")
		tipo := fdiskCmd.String("type", "primaria", "Tipo de particion (primaria o extendida).")
		fit := fdiskCmd.String("fit", "ff", "Tipo de ajuste (BF, FF, WF).")
		name := fdiskCmd.String("name", "", "Nombre de la particion.")

		if err := fdiskCmd.Parse(args); err != nil {
			return err
		}
		if *diskName == "" {
			return fmt.Errorf("el parametro -diskName es obligatorio para fdisk")
		}
		if *size <= 0 {
			return fmt.Errorf("el parametro -size es obligatorio y debe ser positivo")
		}

		// Normalizar el parametro tipo para que RunFdisk reciba 'P', 'E' o 'L'
		tipoVal := strings.ToUpper(strings.TrimSpace(*tipo))
		switch tipoVal {
		case "PRIMARIA", "PRIMARIO", "P":
			tipoVal = "P"
		case "EXTENDIDA", "EXTENDIDO", "E":
			tipoVal = "E"
		case "LOGICA", "LÓGICA", "LOGICO", "L":
			tipoVal = "L"
		default:
			return fmt.Errorf("el parametro -type no es valido: %s. Use 'P', 'E' o 'L'", *tipo)
		}

		// Normalizar fit a forma esperada (FF/BF/WF)
		fitVal := strings.ToUpper(strings.TrimSpace(*fit))

		return commands.RunFdisk(w, *size, *unit, *diskName, tipoVal, fitVal, *name)

	case "mount":
		mountCmd := flag.NewFlagSet("mount", flag.ContinueOnError)
		mountCmd.SetOutput(io.Discard)
		diskName := mountCmd.String("diskName", "", "Ruta del disco")
		name := mountCmd.String("name", "", "Nombre de la particion")

		if err := mountCmd.Parse(args); err != nil {
			return err
		}
		if *diskName == "" {
			return fmt.Errorf("el parametro -diskName es obligatorio para mount")
		}
		if *name == "" {
			return fmt.Errorf("el parametro -name es obligatorio para mount")
		}

		return commands.RunMount(w, *diskName, *name)

	case "mounted":
		return commands.RunMounted(w)

	case "mkfs":
		mkfsCmd := flag.NewFlagSet("mkfs", flag.ContinueOnError)
		mkfsCmd.SetOutput(io.Discard)
		id := mkfsCmd.String("id", "", "ID de la particion montada")
		formatType := mkfsCmd.String("type", "full", "Tipo de formateo (full)")

		if err := mkfsCmd.Parse(args); err != nil {
			return err
		}
		if *id == "" {
			return fmt.Errorf("el parametro -id es obligatorio para mkfs")
		}

		return commands.RunMkfs(w, *id, *formatType)

	case "login":
		loginCmd := flag.NewFlagSet("login", flag.ContinueOnError)
		loginCmd.SetOutput(io.Discard)
		user := loginCmd.String("user", "", "Nombre de usuario")
		pass := loginCmd.String("pass", "", "Contrasena del usuario")
		id := loginCmd.String("id", "", "ID de la particion montada")

		if err := loginCmd.Parse(args); err != nil {
			return err
		}
		if *user == "" {
			return fmt.Errorf("el parametro -user es obligatorio para login")
		}
		if *pass == "" {
			return fmt.Errorf("el parametro -pass es obligatorio para login")
		}

		return commands.RunLogin(w, *user, *pass, *id)

	case "logout":
		return commands.RunLogout(w)

	case "cat":
		catCmd := flag.NewFlagSet("cat", flag.ContinueOnError)
		catCmd.SetOutput(io.Discard)
		files := make(map[string]*string)
		for i := 1; i <= 10; i++ {
			flagName := fmt.Sprintf("file%d", i)
			files[flagName] = catCmd.String(flagName, "", fmt.Sprintf("Archivo %d a mostrar", i))
		}

		if err := catCmd.Parse(args); err != nil {
			return err
		}

		fileMap := make(map[string]string)
		for flagName, flagValue := range files {
			if *flagValue != "" {
				fileMap[flagName] = *flagValue
			}
		}

		if len(fileMap) == 0 {
			return fmt.Errorf("debe especificar al menos un archivo con -file1")
		}

		return commands.RunCat(w, fileMap)

	case "mkgrp":
		mkgrpCmd := flag.NewFlagSet("mkgrp", flag.ContinueOnError)
		mkgrpCmd.SetOutput(io.Discard)
		groupName := mkgrpCmd.String("name", "", "Nombre del grupo a crear")

		if err := mkgrpCmd.Parse(args); err != nil {
			return err
		}
		if *groupName == "" {
			return fmt.Errorf("el parametro -name es obligatorio para mkgrp")
		}

		return commands.RunMkgrp(w, *groupName)

	case "mkusr":
		mkusrCmd := flag.NewFlagSet("mkusr", flag.ContinueOnError)
		mkusrCmd.SetOutput(io.Discard)
		username := mkusrCmd.String("user", "", "Nombre del usuario a crear")
		password := mkusrCmd.String("pass", "", "Contrasena del usuario")
		groupName := mkusrCmd.String("grp", "", "Grupo al que pertenece el usuario")

		if err := mkusrCmd.Parse(args); err != nil {
			return err
		}
		if *username == "" || *password == "" || *groupName == "" {
			return fmt.Errorf("los parametros -user, -pass y -grp son obligatorios para mkusr")
		}

		return commands.RunMkusr(w, *username, *password, *groupName)

	case "mkfile":
		mkfileCmd := flag.NewFlagSet("mkfile", flag.ContinueOnError)
		mkfileCmd.SetOutput(io.Discard)
		path := mkfileCmd.String("path", "", "Ruta del archivo a crear")
		recursive := mkfileCmd.Bool("r", false, "Crear directorios padre si no existen")
		size := mkfileCmd.Int("size", 0, "Tamano del archivo en bytes")
		cont := mkfileCmd.String("cont", "", "Archivo del sistema con contenido")
		force := mkfileCmd.Bool("f", false, "Confirmar sobrescritura si el archivo ya existe")
		overwrite := mkfileCmd.Bool("overwrite", false, "Confirmar sobrescritura si el archivo ya existe")

		if err := mkfileCmd.Parse(args); err != nil {
			return err
		}
		if *path == "" {
			return fmt.Errorf("el parametro -path es obligatorio para mkfile")
		}

		return commands.RunMkfile(w, *path, *recursive, *size, *cont, commands.MkfileOptions{
			Force:       *force || *overwrite,
			Interactive: interactive,
		})

	case "mkdir":
		mkdirCmd := flag.NewFlagSet("mkdir", flag.ContinueOnError)
		mkdirCmd.SetOutput(io.Discard)
		path := mkdirCmd.String("path", "", "Ruta del directorio a crear")
		parents := mkdirCmd.Bool("p", false, "Crear directorios padre si no existen")

		if err := mkdirCmd.Parse(args); err != nil {
			return err
		}
		if *path == "" {
			return fmt.Errorf("el parametro -path es obligatorio para mkdir")
		}

		return commands.RunMkdir(w, *path, *parents)

	case "rep":
		repCmd := flag.NewFlagSet("rep", flag.ContinueOnError)
		repCmd.SetOutput(io.Discard)
		name := repCmd.String("name", "", "Nombre del reporte (mbr, disk, inode, block, bm_inode, bm_block, tree, sb, file, ls)")
		path := repCmd.String("path", "", "Ruta donde guardar el reporte")
		id := repCmd.String("id", "", "ID de la particion montada")
		pathFileLs := repCmd.String("path_file_ls", "", "Ruta del archivo o carpeta (para reportes file y ls)")

		if err := repCmd.Parse(args); err != nil {
			return err
		}
		if *name == "" || *path == "" || *id == "" {
			return fmt.Errorf("los parametros -name, -path e -id son obligatorios para rep")
		}

		return commands.RunRep(w, *name, *path, *id, *pathFileLs)

	default:
		return fmt.Errorf("comando no reconocido: %s", command)
	}
}

func startCLI() {
	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("╰─➤ ")
		if !scanner.Scan() {
			break
		}

		line := scanner.Text()

		if strings.ToLower(line) == "exit" {
			fmt.Println("Exiting...")
			break
		}

		//verificar si es un comentario
		if isComment(line) {
			fmt.Println("💬 Comentario ignorado")
			continue
		}

		//remover comentarios inline
		line = removeInlineComment(line)

		//despues de remover comentarios
		if strings.TrimSpace(line) == "" {
			continue
		}

		parts := parseArguments(line)

		if len(parts) == 0 {
			continue
		}

		command := strings.ToLower(parts[0])
		args := parts[1:]

		if err := executeCommand(os.Stdout, command, args, line, true); err != nil {
			fmt.Printf("Error: %v\n", err)
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "Error reading input:", err)
	}
}

func parseArguments(line string) []string {
	var args []string
	var current strings.Builder
	inQuotes := false
	quoteChar := byte(0)

	for i := 0; i < len(line); i++ {
		char := line[i]

		if !inQuotes {
			switch char {
			case '"', '\'':
				inQuotes = true
				quoteChar = char
				current.WriteByte(char)
			case ' ', '\t':
				if current.Len() > 0 {
					args = append(args, current.String())
					current.Reset()
				}
			default:
				current.WriteByte(char)
			}
		} else {
			current.WriteByte(char)
			if char == quoteChar {
				inQuotes = false
				quoteChar = 0
			}
		}
	}

	if current.Len() > 0 {
		args = append(args, current.String())
	}

	return args
}
