package commands

import (
	"fmt"
	"io"
	"strconv"
	"strings"
)

func ExecuteMkusr(username, password, groupName string) {
	_ = RunMkusr(GetOutputWriter(), username, password, groupName)
}

func RunMkusr(w io.Writer, username, password, groupName string) error {
	return WithOutputWriter(w, func() error {
		//verificar sesion activa
		if err := RequireActiveSessionErr(); err != nil {
			return err
		}

		//validar parametros obligatorios
		if username == "" {
			err := fmt.Errorf("el parametro -user es obligatorio para mkusr")
			outPrintf("Error: %v.\n", err)
			return err
		}
		if password == "" {
			err := fmt.Errorf("el parametro -pass es obligatorio para mkusr")
			outPrintf("Error: %v.\n", err)
			return err
		}
		if groupName == "" {
			err := fmt.Errorf("el parametro -grp es obligatorio para mkusr")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//validar longitud de parametros
		if len(username) > 10 {
			err := fmt.Errorf("el nombre de usuario no puede exceder 10 caracteres (actual: %d)", len(username))
			outPrintf("Error: %v\n", err)
			return err
		}
		if len(password) > 10 {
			err := fmt.Errorf("la contrasena no puede exceder 10 caracteres (actual: %d)", len(password))
			outPrintf("Error: %v\n", err)
			return err
		}
		if len(groupName) > 10 {
			err := fmt.Errorf("el nombre del grupo no puede exceder 10 caracteres (actual: %d)", len(groupName))
			outPrintf("Error: %v\n", err)
			return err
		}

		//obtener sesion actual
		session := GetCurrentSession()
		if session == nil {
			err := fmt.Errorf("no se pudo obtener la sesion actual")
			outPrintf("Error: %v.\n", err)
			return err
		}

		//verificar que solo root puede crear usuarios
		if session.User != "root" {
			err := fmt.Errorf("solo el usuario 'root' puede crear usuarios; usuario actual: '%s'", session.User)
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

		//crear el usuario en el archivo users.txt
		err := createUserInUsersFile(mounted, username, password, groupName)
		if err != nil {
			errMsg := fmt.Errorf("error al crear el usuario '%s': %v", username, err)
			outPrintf("Error: %v\n", errMsg)
			return errMsg
		}

		outPrintf("Usuario '%s' creado exitosamente.\n", username)
		outPrintf("   Usuario: %s\n", username)
		outPrintf("   Grupo: %s\n", groupName)
		return nil
	})
}

// crear usuario en el archivo users.txt
func createUserInUsersFile(mounted *MountedPartition, username, password, groupName string) error {
	currentContent, err := ReadUsersFileContent(mounted)
	if err != nil {
		return fmt.Errorf("error al leer users.txt: %v", err)
	}

	//validar grupo, usuario duplicado y obtener siguiente UID unico
	nextUID, err := validateAndGetNextUID(currentContent, username, groupName)
	if err != nil {
		return err
	}

	//crear la nueva linea del usuario con UID unico
	newUserLine := fmt.Sprintf("%d,U,%s,%s,%s\n", nextUID, groupName, username, password)
	newContent := currentContent + newUserLine

	err = WriteUsersFileContent(mounted, newContent)
	if err != nil {
		return fmt.Errorf("error al escribir users.txt: %v", err)
	}

	outPrintf("Usuario '%s' registrado en users.txt (UID=%d, grupo=%s)\n", username, nextUID, groupName)
	return nil
}

// validar que el usuario no existe, el grupo existe y calcular el siguiente UID unico
func validateAndGetNextUID(content, username, groupName string) (int, error) {
	lines := strings.Split(content, "\n")
	maxUID := 0
	groupExists := false

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.Split(line, ",")
		if len(parts) >= 3 {
			idStr := strings.TrimSpace(parts[0])
			tipo := strings.TrimSpace(parts[1])

			//convertir id a entero
			id, err := strconv.Atoi(idStr)
			if err != nil {
				continue
			}

			if tipo == "G" && id != 0 {
				name := strings.TrimSpace(parts[2])
				if name == groupName {
					groupExists = true
					outPrintf("Grupo '%s' encontrado con GID=%d\n", groupName, id)
				}
			} else if tipo == "U" && id != 0 {
				if id > maxUID {
					maxUID = id
				}
				if len(parts) >= 4 {
					existingUsername := strings.TrimSpace(parts[3])
					if existingUsername == username {
						return 0, fmt.Errorf("el usuario '%s' ya existe", username)
					}
				}
			}
		}
	}

	//verificar que el grupo existe
	if !groupExists {
		return 0, fmt.Errorf("el grupo '%s' no existe", groupName)
	}

	return maxUID + 1, nil
}
