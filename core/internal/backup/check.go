package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"minecraft-manager/internal/i18n"
)

const CodeDamaged = "backup.damaged"

const (
	checkEvery = 24 * time.Hour
	// lo que se relee cada vez, para no ocupar el disco un rato largo
	checkPart = 2 << 30
	// el maximo que acepta restic
	maxCheckParts = 256
)

// restic termina asi solo cuando reviso y encontro algo mal, no cuando no pudo revisar
const damagedReason = "repository contains errors"

type Check struct {
	Time    time.Time `json:"time,omitzero"`
	Damaged bool      `json:"damaged,omitempty"`
	Part    int       `json:"part,omitempty"`
}

func (c Check) Due() bool {
	return !c.Damaged && time.Since(c.Time) > checkEvery
}

func (s Store) checkFile() string {
	return filepath.Join(s.Root, s.Name, "check.json")
}

func (s Store) LastCheck() Check {
	var last Check
	data, err := os.ReadFile(s.checkFile())
	if err != nil || json.Unmarshal(data, &last) != nil {
		return Check{}
	}
	return last
}

// Verify vuelve a leer lo guardado: que la lista de copias se vea bien no dice
// nada de los datos. si no es full, relee una parte distinta cada vez
func (s Store) Verify(full bool) error {
	last := s.LastCheck()
	parts := min(int((s.Bytes()+checkPart-1)/checkPart), maxCheckParts)
	next := Check{Part: last.Part}
	args := []string{"check", "--read-data"}
	if full = full || parts <= 1; !full {
		next.Part = last.Part%parts + 1
		args = []string{"check", fmt.Sprintf("--read-data-subset=%d/%d", next.Part, parts)}
	}

	s.unlock()
	_, err := s.run(context.Background(), runOptions{}, args...)
	var known *i18n.Error
	found := errors.As(err, &known) && known.Code == CodeDamaged
	if err != nil && !found {
		return err
	}
	// que otra parte este bien no arregla la que estaba mal
	next.Time, next.Damaged = time.Now(), found || (last.Damaged && !full)
	data, encodeErr := json.Marshal(next)
	if encodeErr == nil {
		encodeErr = os.WriteFile(s.checkFile(), data, 0644)
	}
	if err != nil {
		return err
	}
	return encodeErr
}
