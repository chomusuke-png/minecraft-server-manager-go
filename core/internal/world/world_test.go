package world

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func tag(kind byte, name string, payload ...byte) []byte {
	out := binary.BigEndian.AppendUint16([]byte{kind}, uint16(len(name)))
	return append(append(out, name...), payload...)
}

func compound(name string, children ...[]byte) []byte {
	return append(tag(tagCompound, name, bytes.Join(children, nil)...), tagEnd)
}

func long(name string, value int64) []byte {
	return tag(tagLong, name, binary.BigEndian.AppendUint64(nil, uint64(value))...)
}

func write(t *testing.T, path string, data []byte) {
	t.Helper()
	var out bytes.Buffer
	zip := gzip.NewWriter(&out)
	zip.Write(data)
	zip.Close()
	os.MkdirAll(filepath.Dir(path), 0755)
	if err := os.WriteFile(path, out.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, dir string) Info {
	t.Helper()
	info, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	if got := read(t, dir); got != (Info{}) {
		t.Fatalf("sin mundo: %+v", got)
	}

	// con un poco de cada tipo antes, para comprobar que se los salta
	write(t, filepath.Join(dir, "world", "level.dat"), compound("", compound("Data",
		tag(tagByte, "hardcore", 1),
		tag(tagShort, "s", 0, 1),
		tag(tagInt, "version", 0, 0, 0, 1),
		tag(tagDouble, "d", make([]byte, 8)...),
		tag(tagString, "LevelName", 0, 2, 'h', 'i'),
		tag(tagByteArray, "b", 0, 0, 0, 2, 1, 2),
		tag(tagIntArray, "i", 0, 0, 0, 1, 0, 0, 0, 1),
		tag(tagLongArray, "l", append([]byte{0, 0, 0, 1}, make([]byte, 8)...)...),
		tag(tagList, "vacia", tagEnd, 0, 0, 0, 0),
		tag(tagList, "lista", append([]byte{tagCompound, 0, 0, 0, 1}, append(long("DayTime", 5), tagEnd)...)...),
		compound("otro", long("DayTime", 7)),
		long("DayTime", 42*ticksPerDay+13000),
		long("Time", 90*ticksPerSecond+1),
		tag(tagByte, "Difficulty", 3),
		compound("WorldGenSettings", tag(tagByte, "bonus_chest", 0), long("seed", -5107990269619555461)),
	)))
	got := read(t, dir)
	if got.Days == nil || *got.Days != 42 || got.Played == nil || *got.Played != 90 {
		t.Errorf("tiempos: %+v", got)
	}
	if got.Difficulty != "hard" || !got.Hardcore || got.Seed != "-5107990269619555461" {
		t.Errorf("got %+v", got)
	}

	// 26.1 en adelante, en un mundo con otro nombre
	os.WriteFile(filepath.Join(dir, "server.properties"), []byte("level-name=nuevo\n"), 0644)
	world := filepath.Join(dir, "nuevo")
	write(t, filepath.Join(world, "level.dat"), compound("", compound("Data",
		compound("difficulty_settings", tag(tagString, "difficulty", 0, 4, 'e', 'a', 's', 'y'), tag(tagByte, "hardcore", 0)),
		long("Time", 40))))
	if got := read(t, dir); got.Days != nil || got.Seed != "" || got.Difficulty != "easy" || got.Hardcore || *got.Played != 2 {
		t.Errorf("sin los archivos aparte: %+v", got)
	}
	write(t, filepath.Join(world, "data", "minecraft", "world_clocks.dat"), compound("",
		tag(tagInt, "DataVersion", 0, 0, 0, 1),
		compound("data", compound("minecraft:the_end", long("total_ticks", 4)), compound("minecraft:overworld", long("total_ticks", 3*ticksPerDay-1)))))
	write(t, filepath.Join(world, "data", "minecraft", "world_gen_settings.dat"), compound("", compound("data", long("seed", 1))))
	if got := read(t, dir); got.Days == nil || *got.Days != 2 || got.Seed != "1" {
		t.Errorf("con los archivos aparte: %+v", got)
	}
}

func TestReadBrokenFile(t *testing.T) {
	dir := t.TempDir()
	level := filepath.Join(dir, "world", "level.dat")
	for name, data := range map[string][]byte{
		"vacio":           {},
		"cortado":         compound("", compound("Data", long("DayTime", 1)))[:20],
		"largo negativo":  compound("", tag(tagByteArray, "b", 0xff, 0xff, 0xff, 0xff)),
		"lista sin tipo":  compound("", tag(tagList, "l", tagEnd, 0x7f, 0xff, 0xff, 0xff)),
		"tipo inventado":  compound("", tag(99, "x")),
		"anidado de mas":  append(tag(tagCompound, ""), bytes.Repeat(tag(tagCompound, "a"), maxDepth+10)...),
		"no es un objeto": tag(tagByte, "", 1),
	} {
		write(t, level, data)
		if info, err := Read(dir); err == nil {
			t.Errorf("%s: %+v", name, info)
		}
	}
}
