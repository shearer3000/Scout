package crawler

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type crawlLogFile struct {
	file     *os.File
	writeErr error
}

func openCrawlLog(now time.Time) (*crawlLogFile, error) {
	if err := os.MkdirAll("logs", 0750); err != nil {
		return nil, fmt.Errorf("create crawl log directory: %w", err)
	}
	filename := filepath.Join("logs", "scout-"+now.Format("2006-01-02")+".log")
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0640)
	if err != nil {
		return nil, fmt.Errorf("open crawl log: %w", err)
	}
	return &crawlLogFile{file: file}, nil
}

func (log *crawlLogFile) Write(data []byte) (int, error) {
	n, err := log.file.Write(data)
	// slog does not return write errors, so retain them for the crawl's caller.
	if err != nil && log.writeErr == nil {
		log.writeErr = fmt.Errorf("write crawl log: %w", err)
	}
	return n, err
}

func (log *crawlLogFile) Close() error {
	err := log.file.Close()
	if err != nil {
		err = fmt.Errorf("close crawl log: %w", err)
	}
	return errors.Join(log.writeErr, err)
}
