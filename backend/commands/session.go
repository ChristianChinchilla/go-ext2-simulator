package commands

import (
	"fmt"
)

// estructura para manejar la sesion activa
type Session struct {
	User        string
	Group       string
	PartitionID string
	IsActive    bool
}

// variable global para la sesion activa
var currentSession *Session

// iniciar sesion
func StartSession(user, group, partitionID string) {
	currentSession = &Session{
		User:        user,
		Group:       group,
		PartitionID: partitionID,
		IsActive:    true,
	}
}

// cerrar sesion
func EndSession() {
	currentSession = nil
}

// reinicia el estado en memoria de montajes y sesion activa de forma segura
func ResetRuntimeState() {
	executionMu.Lock()
	defer executionMu.Unlock()

	mountedPartitions = nil
	diskCounters = make(map[string]int)
	diskLetters = make(map[string]byte)
	currentSession = nil
}

// verificar si hay sesion activa
func IsSessionActive() bool {
	return currentSession != nil && currentSession.IsActive
}

// obtener sesion actual
func GetCurrentSession() *Session {
	if currentSession != nil && currentSession.IsActive {
		return currentSession
	}
	return nil
}

// verificar sesion y mostrar error si no existe
func RequireActiveSession() bool {
	if !IsSessionActive() {
		outPrintln("Error: No existe una sesion activa. Use el comando 'login' para iniciar sesion.")
		return false
	}
	return true
}

// verificar sesion retornando error explicito si no existe
func RequireActiveSessionErr() error {
	if !IsSessionActive() {
		err := fmt.Errorf("no existe una sesion activa; use el comando 'login' para iniciar sesion")
		outPrintf("Error: %v.\n", err)
		return err
	}
	return nil
}

// mostrar informacion de la sesion actual
func ShowCurrentSession() {
	if session := GetCurrentSession(); session != nil {
		outPrintf("Sesion activa:\n")
		outPrintf("   Usuario: %s\n", session.User)
		outPrintf("   Grupo: %s\n", session.Group)
		outPrintf("   Particion: %s\n", session.PartitionID)
	} else {
		outPrintln("No hay sesion activa.")
	}
}
