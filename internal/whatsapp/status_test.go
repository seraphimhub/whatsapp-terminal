package whatsapp

import "testing"

func TestIsStatusChat(t *testing.T) {
	if !IsStatusChat("status@broadcast") {
		t.Fatal("status broadcast jid should be recognized")
	}
	for _, jid := range []string{"628111@s.whatsapp.net", "123@g.us", "status@other", "broadcast@broadcast"} {
		if IsStatusChat(jid) {
			t.Fatalf("%q should not be a status chat", jid)
		}
	}
}
