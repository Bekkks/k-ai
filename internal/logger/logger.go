package logger

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"time"
)

// Logger обертка над стандартным log.Logger с поддержкой записи в файл
type Logger struct {
	fileLogger *log.Logger
	consoleLogger *log.Logger
	file *os.File
}

var defaultLogger *Logger

// Init инициализирует глобальный логгер с записью в файл
func Init(logDir string) error {
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return fmt.Errorf("failed to create log directory: %w", err)
	}

	// Создаем имя файла с датой
	logFileName := fmt.Sprintf("app_%s.log", time.Now().Format("2006-01-02"))
	logFilePath := filepath.Join(logDir, logFileName)

	// Открываем файл для записи (append mode)
	file, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return fmt.Errorf("failed to open log file: %w", err)
	}

	// Создаем multi-writer для записи и в файл, и в консоль
	multiWriter := io.MultiWriter(os.Stdout, file)

	// Создаем логгеры
	fileLogger := log.New(file, "", log.LstdFlags|log.Lmicroseconds)
	consoleLogger := log.New(multiWriter, "", log.LstdFlags)

	defaultLogger = &Logger{
		fileLogger:    fileLogger,
		consoleLogger: consoleLogger,
		file:          file,
	}

	return nil
}

// Get возвращает глобальный логгер
func Get() *Logger {
	if defaultLogger == nil {
		// Fallback: если не инициализирован, используем только консоль
		defaultLogger = &Logger{
			consoleLogger: log.New(os.Stdout, "", log.LstdFlags),
		}
	}
	return defaultLogger
}

// Close закрывает файл лога
func (l *Logger) Close() error {
	if l.file != nil {
		return l.file.Close()
	}
	return nil
}

// Printf логирует с форматированием
func (l *Logger) Printf(format string, v ...interface{}) {
	msg := fmt.Sprintf(format, v...)
	if l.consoleLogger != nil {
		l.consoleLogger.Println(msg)
	}
	if l.fileLogger != nil {
		l.fileLogger.Println(msg)
	}
}

// Print логирует сообщение
func (l *Logger) Print(v ...interface{}) {
	msg := fmt.Sprint(v...)
	if l.consoleLogger != nil {
		l.consoleLogger.Println(msg)
	}
	if l.fileLogger != nil {
		l.fileLogger.Println(msg)
	}
}

// Println логирует сообщение с новой строкой
func (l *Logger) Println(v ...interface{}) {
	if l.consoleLogger != nil {
		l.consoleLogger.Println(v...)
	}
	if l.fileLogger != nil {
		l.fileLogger.Println(v...)
	}
}

// Fatalf логирует и завершает программу
func (l *Logger) Fatalf(format string, v ...interface{}) {
	msg := fmt.Sprintf(format, v...)
	if l.consoleLogger != nil {
		l.consoleLogger.Fatalln(msg)
	}
	if l.fileLogger != nil {
		l.fileLogger.Fatalln(msg)
	}
}

// Глобальные функции для удобства
func Printf(format string, v ...interface{}) {
	Get().Printf(format, v...)
}

func Print(v ...interface{}) {
	Get().Print(v...)
}

func Println(v ...interface{}) {
	Get().Println(v...)
}

func Fatalf(format string, v ...interface{}) {
	Get().Fatalf(format, v...)
}
