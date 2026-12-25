package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCheckDue(t *testing.T) {
	for _, each := range []struct {
		check Check
		want  bool
	}{
		{Check{}, true},
		{Check{Time: time.Now().Add(-time.Hour)}, false},
		{Check{Time: time.Now().Add(-25 * time.Hour)}, true},
		{Check{Time: time.Now().Add(-25 * time.Hour), Damaged: true}, false},
	} {
		if got := each.check.Due(); got != each.want {
			t.Errorf("%+v: got %v", each.check, got)
		}
	}
}

func TestVerifyFindsDamage(t *testing.T) {
	store := resticStore(t)
	t.Parallel()
	dir := server(t)
	if _, err := store.Create(dir, CreateOptions{Kind: KindManual}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.Verify(false); err != nil || store.LastCheck().Damaged || store.LastCheck().Time.IsZero() {
		t.Fatalf("got %v %+v", err, store.LastCheck())
	}

	packs, _ := filepath.Glob(filepath.Join(store.repository(), "data", "*", "*"))
	if len(packs) == 0 {
		t.Fatal("no hay datos")
	}
	for _, pack := range packs {
		data, err := os.ReadFile(pack)
		if err != nil {
			t.Fatal(err)
		}
		data[len(data)/4] ^= 0xff
		_ = os.Chmod(pack, 0600)
		if err := os.WriteFile(pack, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if copies, err := store.List(); err != nil || len(copies) != 1 {
		t.Fatalf("la lista no se entera del dano: %v (%v)", copies, err)
	}
	if err := store.Verify(true); codeOf(err) != CodeDamaged || !store.LastCheck().Damaged {
		t.Fatalf("got %v %+v", err, store.LastCheck())
	}

	// no poder revisar no es lo mismo que encontrar dano
	broken := store
	broken.Name = "otra"
	if err := broken.Verify(true); codeOf(err) != CodeFailed || broken.LastCheck().Damaged {
		t.Errorf("got %v %+v", err, broken.LastCheck())
	}
}
