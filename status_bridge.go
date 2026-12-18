package app

import (
	"wa/internal/export"
	"wa/internal/storage"
)

// StatusMsg builds a Msg view of a status so the existing download and
// preview code can work with status media.
func statusAsMsg(st *storage.Status) storage.Msg {
	return storage.Msg{
		ID:     st.ID,
		Sender: st.Sender,
		Name:   st.Name,
		TS:     st.TS,
		Text:   st.Text,
		Raw:    st.Raw,
		Thumb:  st.Thumb,
	}
}

// ExportChat writes one conversation using the active store.
func ExportChat(chatJID, dir string) (string, string, error) {
	return export.ExportChat(store, chatJID, dir)
}
