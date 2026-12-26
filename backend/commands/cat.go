package commands

import (
	"backend/structs"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"strings"
)

func ExecuteCat(files map[string]string) {
	_ = RunCat(GetOutputWriter(), files)
}

func RunCat(w io.Writer, files map[string]string) error {
	return WithOutputWriter(w, func() error {
		//verificar sesion activa
		if err := RequireActiveSessionErr(); err != nil {
			return err
		}

		//validar que se proporcione al menos un archivo
		if len(files) == 0 {
			err := fmt.Errorf("debe especificar al menos un archivo con -file1")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//sesion actual
		session := GetCurrentSession()
		if session == nil {
			err := fmt.Errorf("no se pudo obtener la sesion actual")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//buscar la particion
		mounted := GetMountedPartition(session.PartitionID)
		if mounted == nil {
			err := fmt.Errorf("no se encontro la particion montada con ID '%s'", session.PartitionID)
			outPrintf("Error: %v.\n", err)
			return err
		}

		outPrintln("Contenido de los archivos:")
		outPrintln("========================================")

		var firstErr error
		//procesar archivos en orden (-file1 .. -file10)
		shown := 0
		for i := 1; i <= 10; i++ {
			fileKey := fmt.Sprintf("file%d", i)
			filePath, exists := files[fileKey]

			if !exists {
				continue
			}

			if shown > 0 {
				outPrintln("----------------------------------------")
			}
			shown++

			if filePath == "" {
				err := fmt.Errorf("el parametro -%s esta vacio", fileKey)
				outPrintf("Error: %v.\n", err)
				if firstErr == nil {
					firstErr = err
				}
				continue
			}

			outPrintf("Archivo: %s\n", filePath)

			//leer el archivo del sistema de archivos
			content, err := readFileFromEXT2WithPermissions(mounted, filePath, session.User)
			if err != nil {
				outPrintf("Error: %v\n", err)
				if firstErr == nil {
					firstErr = err
				}
				continue
			}

			//mostrar contenido
			outPrint(content)
			if !strings.HasSuffix(content, "\n") {
				outPrintln()
			}
		}

		outPrintln("========================================")
		return firstErr
	})
}

// leer archivo del sistema
func readFileFromEXT2WithPermissions(mounted *MountedPartition, filePath string, currentUser string) (string, error) {
	//abrir el archivo del disco
	file, err := os.OpenFile(mounted.Path, os.O_RDWR, 0644)
	if err != nil {
		return "", fmt.Errorf("error al abrir el disco: %v", err)
	}
	defer file.Close()

	//obtener particion
	_, superblock, err := getPartitionAndSuperblock(file, mounted)
	if err != nil {
		return "", err
	}

	//impedir acceso de usuarios no autorizados al archivo de credenciales users.txt
	if isProtectedSystemFile(filePath) && currentUser != "root" {
		return "", fmt.Errorf("sin permisos de lectura para el archivo '%s'", filePath)
	}

	//navegacion por rutas completas
	inodeIndex, err := findFileAtPath(file, superblock, filePath)
	if err != nil {
		return "", fmt.Errorf("archivo '%s' no encontrado", filePath)
	}

	//leer el inodo del archivo
	inodePosition := superblock.S_inode_start + (inodeIndex * superblock.S_inode_s)
	file.Seek(inodePosition, 0)
	var fileInode structs.Inodos
	if err := binary.Read(file, binary.LittleEndian, &fileInode); err != nil {
		return "", fmt.Errorf("error al leer el inodo del archivo: %v", err)
	}

	//verificar que es un archivo
	if fileInode.I_type != '1' {
		return "", fmt.Errorf("'%s' no es un archivo", filePath)
	}

	//verificar permisos de lectura para propietario, grupo u otros
	allowed, permErr := hasReadPermission(file, superblock, &fileInode, currentUser)
	if permErr != nil || !allowed {
		return "", fmt.Errorf("sin permisos de lectura para el archivo '%s'", filePath)
	}

	//leer el contenido del archivo
	content, err := readFileContentMultiBlock(file, superblock, &fileInode)
	if err != nil {
		return "", fmt.Errorf("error al leer el contenido del archivo: %v", err)
	}

	return content, nil
}

// verificar permisos de lectura por propietario, grupo u otros
func hasReadPermission(file *os.File, superblock *structs.SuperBloque, inode *structs.Inodos, currentUser string) (bool, error) {
	return hasInodePermission(file, superblock, inode, currentUser, PermRead)
}

func findFileAtPath(file *os.File, superblock *structs.SuperBloque, filePath string) (int64, error) {
	//parsear
	parsedPath := parsePath(filePath)
	if parsedPath == nil {
		return -1, fmt.Errorf("ruta inválida: %s", filePath)
	}

	//si no es absoluta
	if !parsedPath.IsAbsolute {
		return findFileInRootDirectory(file, superblock, filePath)
	}

	//navegar hasta el directorio padre
	currentInodeIndex := int64(0)

	for _, dirName := range parsedPath.Directories {
		nextInode, err := findInodeInDirectory(file, superblock, currentInodeIndex, dirName)
		if err != nil {
			return -1, fmt.Errorf("directorio '%s' no encontrado", dirName)
		}
		currentInodeIndex = nextInode
	}

	//buscar el archivo en el directorio final
	fileInode, err := findInodeInDirectory(file, superblock, currentInodeIndex, parsedPath.FileName)
	if err != nil {
		return -1, fmt.Errorf("archivo '%s' no encontrado", parsedPath.FileName)
	}

	return fileInode, nil
}
