package main

import (
	"fmt"
	"os"
	"sync"
	"time"
)

// Logger appends to a file and, when verbose, mirrors to stderr.
type Logger struct {
	mu      sync.Mutex
	f       *os.File
	verbose bool
}

func NewLogger(path string, verbose bool) *Logger {
	l := &Logger{verbose: verbose}
	if path != "" {
		if f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			l.f = f
		}
	}
	return l
}

func (l *Logger) Printf(format string, args ...any) {
	line := fmt.Sprintf("%s %s\n", time.Now().Format("2006-01-02 15:04:05"),
		fmt.Sprintf(format, args...))
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		l.f.WriteString(line)
	}
	if l.verbose {
		os.Stderr.WriteString(line)
	}
}

func (l *Logger) Close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
}
