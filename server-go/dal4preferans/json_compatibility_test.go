package dal4preferans

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/sneat-co/preferans/server-go/facade4preferans"
)

func TestGameCodecPreservesLegacyBytes(t *testing.T) {
	started := startedGameRecord(t)
	started.ID = "<game>&"
	started.Revision = 9007199254740993
	for _, game := range []facade4preferans.GameRecord{started, {Engine: started.Engine}} {
		want, err := json.Marshal(game)
		if err != nil {
			t.Fatal(err)
		}
		persisted, err := encodeGame(game)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(persisted.RecordJSON, want) {
			t.Fatalf("game bytes = %s, legacy = %s", persisted.RecordJSON, want)
		}
		decoded, err := decodeGame(game.ID, persisted)
		if err != nil {
			t.Fatal(err)
		}
		if decoded.ID != game.ID || decoded.Revision != game.Revision {
			t.Fatalf("decoded ID/revision = %q/%d, want %q/%d", decoded.ID, decoded.Revision, game.ID, game.Revision)
		}
	}
}
