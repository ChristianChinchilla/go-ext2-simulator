package commands

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

func ExecuteMkgrp(groupName string) {
	_ = RunMkgrp(GetOutputWriter(), groupName)
}

func RunMkgrp(w io.Writer, groupName string) error {
	return WithOutputWriter(w, func() error {
		//verificar sesion activa
		if err := RequireActiveSessionErr(); err != nil {
			return err
		}

		//validar parametros
		if groupName == "" {
			err := fmt.Errorf("el parametro -name es obligatorio para mkgrp")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//obtener sesion actual
		session := GetCurrentSession()
		if session == nil {
			err := fmt.Errorf("no se pudo obtener la sesion actual")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//verificar que solo root puede crear grupos
		if session.User != "root" {
			err := fmt.Errorf("solo el usuario 'root' puede crear grupos; usuario actual: '%s'", session.User)
			outPrintf("Error: %v\n", err)
			return err
		}

		//buscar la particion montada de la sesion
		mounted := GetMountedPartition(session.PartitionID)
		if mounted == nil {
			err := fmt.Errorf("no se encontro la particion montada con ID '%s'", session.PartitionID)
			outPrintf("Error: %v.\n", err)
			return err
		}

		//crear el grupo en el archivo users.txt
		err := createGroupInUsersFile(mounted, groupName)
		if err != nil {
			errMsg := fmt.Errorf("error al crear el grupo '%s': %v", groupName, err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		outPrintf("Grupo '%s' creado exitosamente.\n", groupName)
		return nil
	})
}

// crear grupo en el archivo users.txt
func createGroupInUsersFile(mounted *MountedPartition, groupName string) error {
	currentContent, err := ReadUsersFileContent(mounted)
	if err != nil {
		return fmt.Errorf("error al leer users.txt: %v", err)
	}

	//verificar que el grupo no existe y obtener el siguiente gid
	nextGID, err := validateAndGetNextGID(currentContent, groupName)
	if err != nil {
		return err
	}

	//crear la nueva linea del grupo
	newGroupLine := fmt.Sprintf("%d,G,%s\n", nextGID, groupName)
	newContent := currentContent + newGroupLine

	err = WriteUsersFileContent(mounted, newContent)
	if err != nil {
		return fmt.Errorf("error al escribir users.txt: %v", err)
	}

	outPrintf("Linea agregada al users.txt: %d,G,%s\n", nextGID, groupName)
	return nil
}

// validar que el grupo no existe y obtener el siguiente gid
func validateAndGetNextGID(content, groupName string) (int, error) {
	lines := strings.Split(content, "\n")
	maxGID := 0

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.Split(line, ",")
		if len(parts) >= 3 {
			gidStr := strings.TrimSpace(parts[0])
			tipo := strings.TrimSpace(parts[1])
			name := strings.TrimSpace(parts[2])

			//convertir gid a entero
			gid, err := strconv.Atoi(gidStr)
			if err != nil {
				continue
			}

			//verificar si el grupo ya existe y actualizar GID maximo solo para grupos
			if tipo == "G" && gid != 0 {
				if name == groupName {
					return 0, fmt.Errorf("el grupo '%s' ya existe", groupName)
				}
				if gid > maxGID {
					maxGID = gid
				}
			}
		}
	}

	return maxGID + 1, nil
}
