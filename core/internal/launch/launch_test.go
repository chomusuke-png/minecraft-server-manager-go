package launch

import (
	"bytes"
	"testing"

	"minecraft-manager/internal/config"
	"minecraft-manager/internal/instance"
)

func TestJavaMismatchSniffer(t *testing.T) {
	cases := []struct {
		name string
		line string
		want bool
	}{
		{
			"java viejo",
			"java.lang.UnsupportedClassVersionError: net/minecraft/server/Main has been compiled by a more recent version of the Java Runtime",
			true,
		},
		{
			// Verificado con Forge 1.16.5 sobre Java 17.
			"java nuevo para un loader pre-1.17",
			"Exception in thread \"main\" java.lang.IllegalAccessError: class cpw.mods.modlauncher.SecureJarHandler cannot access class sun.security.util.ManifestEntryVerifier (in module java.base) because module java.base does not export sun.security.util to unnamed module",
			true,
		},
		{
			"arranque normal",
			"[Server thread/INFO]: Done (53.281s)! For help, type \"help\"",
			false,
		},
		{
			"crash no relacionado con Java",
			"java.lang.OutOfMemoryError: Java heap space",
			false,
		},
	}

	for _, c := range cases {
		var passedThrough bytes.Buffer
		sniffer := &MismatchSniffer{Out: &passedThrough}

		if _, err := sniffer.Write([]byte(c.line)); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if sniffer.Detected() != c.want {
			t.Errorf("%s: detected = %v, want %v", c.name, sniffer.Detected(), c.want)
		}
		if passedThrough.String() != c.line {
			t.Errorf("%s: la salida no pasó intacta", c.name)
		}
	}
}

func TestJavaPathAndRAMFallBackToGlobal(t *testing.T) {
	cfg := &config.Config{JavaPath: "java", RAMGB: 4}

	if got := JavaPath(cfg, &instance.InstanceMeta{}); got != "java" {
		t.Errorf("got %q", got)
	}
	if got := JavaPath(cfg, &instance.InstanceMeta{JavaPath: "runtimes/jdk-21/bin/java"}); got != "runtimes/jdk-21/bin/java" {
		t.Errorf("got %q", got)
	}
	if got := RAM(cfg, &instance.InstanceMeta{}); got != 4 {
		t.Errorf("got %d", got)
	}
	if got := RAM(cfg, &instance.InstanceMeta{RAMGB: 8}); got != 8 {
		t.Errorf("got %d", got)
	}
}
