package ui

import "wa/internal/storage"

// statusAsMsg builds a Msg view of a status so the download and preview code
// can work with status media.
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
