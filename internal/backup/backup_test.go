package backup

import (
	"bytes"
	"errors"
	"testing"

	"brickgate/internal/model"
	"brickgate/internal/store"
)

func TestSeal(t *testing.T) {
	zero := uint32(0)
	in := &Content{Format: Format, Comment: "before the move", Document: model.NewDocument(),
		Accounts: []store.Full{{Account: store.Account{ID: 3, Username: "ana"}, PasswordHash: "hash", VPNSlot: &zero, VPNSerial: "77", Secret: "SECRET", Recovery: "a b"}}}
	packed, err := Pack(in)
	if err != nil {
		t.Fatal(err)
	}
	const phrase = "twelve chars"
	file, err := Seal(packed, phrase)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Open(file, phrase)
	if err != nil || out.Comment != in.Comment || len(out.Document.Objects) != len(in.Document.Objects) {
		t.Fatalf("%+v, %v", out, err)
	}
	if a := store.Accounts(out.Accounts)[0]; a.ID != 3 || a.PasswordHash != "hash" || a.VPNSlot == nil || *a.VPNSlot != 0 || a.VPNSerial != "77" || a.Secret != "SECRET" || a.Recovery != "a b" {
		t.Errorf("%+v", a)
	}
	if again, _ := Seal(packed, phrase); bytes.Equal(again, file) || bytes.Contains(file, []byte("ana")) {
		t.Error("two files are the same, or readable")
	}
	var issues model.Issues
	if _, err := Seal(packed, "eleven char"); !errors.As(err, &issues) {
		t.Error(err)
	}
	changed := func(i int, b byte) []byte { f := bytes.Clone(file); f[i] = b; return f }
	for name, x := range map[string]struct {
		file   []byte
		phrase string
		want   error
	}{
		"wrong passphrase": {file, "another phrase", ErrPassphrase},
		"damaged":          {changed(len(file)-1, file[len(file)-1]^1), phrase, ErrPassphrase},
		"cut":              {file[:len(file)-9], phrase, ErrPassphrase},
		"newer":            {changed(headLen-2, '2'), phrase, ErrNewer},
		"something else":   {[]byte("PK"), phrase, ErrFormat},
	} {
		if _, err := Open(x.file, x.phrase); !errors.Is(err, x.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	in.Format = Format + 1
	packed, _ = Pack(in)
	if _, err := Unpack(packed); !errors.Is(err, ErrNewer) {
		t.Error(err)
	}
}
