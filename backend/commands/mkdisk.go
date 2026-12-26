package commands

import (
	"backend/structs"
	"encoding/binary"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const DisksDirectory = "./disks"

func ExecuteMkdisk(size int, unit string, fit string) {
	_ = RunMkdisk(GetOutputWriter(), size, unit, fit)
}

func RunMkdisk(w io.Writer, size int, unit string, fit string) error {
	return WithOutputWriter(w, func() error {
		var diskSize int64

		unit = strings.ToUpper(unit)

		switch unit {
		case "K":
			diskSize = int64(size) * 1024
		case "M", "":
			diskSize = int64(size) * 1024 * 1024
		default:
			err := fmt.Errorf("unidad invalida '%s'; use 'K' o 'M'", unit)
			outPrintf("Error: %v.\n", err)
			return err
		}

		if diskSize <= 0 {
			err := fmt.Errorf("el parametro -size debe ser mayor que 0")
			outPrintf("Error: %v.\n", err)
			return err
		}

		var fitByte byte

		fit = strings.ToUpper(fit)

		switch fit {
		case "BF":
			fitByte = 'b'
		case "WF":
			fitByte = 'w'
		case "FF", "":
			fitByte = 'f'
		default:
			err := fmt.Errorf("ajuste '%s' no valido; use 'BF', 'WF' o 'FF'", fit)
			outPrintf("Error: %v.\n", err)
			return err
		}

		//validar limites del espacio de trabajo antes de crear el disco
		if err := ValidateWorkspaceDiskLimit(); err != nil {
			outPrintf("Error: %v.\n", err)
			return err
		}
		if err := ValidateWorkspaceStorageForAdditionalBytes(diskSize, ""); err != nil {
			outPrintf("Error: %v.\n", err)
			return err
		}

		//generar nombre automatico del disco dentro del directorio activo
		disksDir := activeDisksDir()
		diskName, err := generateNextDiskName()
		if err != nil {
			outPrintf("Error: %v\n", err)
			return err
		}
		path := filepath.Join(disksDir, diskName)

		//crear directorio si no existe
		if err := os.MkdirAll(disksDir, 0755); err != nil {
			errMsg := fmt.Errorf("no se pudo preparar el directorio de discos")
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		file, err := os.Create(path)
		if err != nil {
			errMsg := fmt.Errorf("no se pudo crear el disco '%s'", diskName)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		defer file.Close()

		chunk := make([]byte, 1024)

		for i := int64(0); i < diskSize/1024; i++ {
			if _, err := file.Write(chunk); err != nil {
				errMsg := fmt.Errorf("error al escribir en el archivo: %v", err)
				outPrintf("Error: %v\n", errMsg)
				return errMsg
			}
		}

		if err := file.Truncate(diskSize); err != nil {
			errMsg := fmt.Errorf("error al truncar el archivo: %v", err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		r := rand.New(rand.NewSource(time.Now().UnixNano()))

		diskSignature := r.Int63()

		mbr := structs.NewMBR(diskSize, fitByte, diskSignature)

		file.Seek(0, 0)
		if err := binary.Write(file, binary.LittleEndian, &mbr); err != nil {
			errMsg := fmt.Errorf("error al escribir el MBR: %v", err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		outPrintf("Disco creado exitosamente en '%s' con tamano %d bytes, ajuste '%s' y firma %d.\n", relativeDiskDisplayPath(path), diskSize, fit, diskSignature)
		return nil
	})
}

func generateNextDiskName() (string, error) {
	disksDir := activeDisksDir()
	//buscar la siguiente letra disponible
	for letter := 'A'; letter <= 'Z'; letter++ {
		diskName := fmt.Sprintf("VDIC-%c.mia", letter)
		fullPath := filepath.Join(disksDir, diskName)

		//si el archivo no existe usar este nombre
		if _, err := os.Stat(fullPath); os.IsNotExist(err) {
			return diskName, nil
		}
	}

	return "", fmt.Errorf("se han agotado los nombres de disco disponibles (VDIC-A a VDIC-Z)")
}
