package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"sync"
)

type spool struct {
	mu      sync.Mutex
	path    string
	maximum int
	items   []envelope
	count   int
}

func openSpool(path string, maximum int) (*spool, error) {
	s := &spool{path: path, maximum: maximum}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	for scanner.Scan() {
		var item envelope
		if json.Unmarshal(scanner.Bytes(), &item) != nil || item.Count <= 0 || len(item.Body) > 4<<20 {
			continue
		}
		if s.count+item.Count > maximum {
			break
		}
		s.items = append(s.items, item)
		s.count += item.Count
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	// Windows cannot replace a file that is still open.
	if err := file.Close(); err != nil {
		return nil, err
	}
	return s, s.rewriteLocked()
}

func (s *spool) add(item envelope) {
	if item.Count <= 0 || len(item.Body) > 4<<20 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.count+item.Count > s.maximum && len(s.items) > 0 {
		// Drop the oldest envelope under pressure, never grow without bound.
		s.count -= s.items[0].Count
		s.items = s.items[1:]
	}
	s.items = append(s.items, item)
	s.count += item.Count
	_ = s.rewriteLocked()
}

func (s *spool) first() envelope {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.items[0]
}

func (s *spool) removeFirst() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.items) == 0 {
		return
	}
	s.count -= s.items[0].Count
	s.items = s.items[1:]
	_ = s.rewriteLocked()
}

func (s *spool) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count
}

func (s *spool) rewriteLocked() error {
	temporary := s.path + ".tmp"
	file, err := os.OpenFile(temporary, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(file)
	for _, item := range s.items {
		if err := encoder.Encode(item); err != nil {
			file.Close()
			return err
		}
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporary, s.path); err != nil {
		return err
	}
	return nil
}

var errSpoolFull = errors.New("collector spool full")
