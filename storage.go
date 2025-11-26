package main

import (
	"encoding/json"
	"os"
)

const DataDir = ".scope"       // La carpeta oculta
const DataFile = ".scope/tasks.json" // El archivo de datos

// CheckInit verifica si Scope ya fue inicializado en esta carpeta
func CheckInit() bool {
	if _, err := os.Stat(DataDir); os.IsNotExist(err) {
		return false
	}
	return true
}

// InitScope crea la carpeta y el archivo vacío
func InitScope() error {
	// Crear directorio (0755 son permisos standard de Unix)
	if err := os.Mkdir(DataDir, 0755); err != nil {
		return err
	}
	// Crear lista vacía de tareas y guardarla
	emptyTasks := []Task{}
	return SaveTasks(emptyTasks)
}

// SaveTasks escribe la lista de tareas al disco
func SaveTasks(tasks []Task) error {
	// Convertir struct a JSON (Indentado para que se vea bonito)
	data, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return err
	}
	// Escribir archivo (0644 permisos lectura/escritura)
	return os.WriteFile(DataFile, data, 0644)
}

// LoadTasks lee las tareas del disco
func LoadTasks() ([]Task, error) {
	data, err := os.ReadFile(DataFile)
	if err != nil {
		return nil, err
	}

	var tasks []Task
	// Convertir JSON a struct
	err = json.Unmarshal(data, &tasks)
	return tasks, err
}