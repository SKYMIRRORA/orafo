package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

type channelKeysPutBody struct {
	Updates []gateway.ChannelKeyUpdate `json:"updates"`
}

type channelKeysView struct {
	Slots []gateway.ChannelKeySlot `json:"slots"`
}

func (s *Server) registerChannelKeys(r chi.Router) {
	r.Get("/developer/models/channels/{channelID}/transport-check", func(w http.ResponseWriter, req *http.Request) {
		if _, ok := modelMetadataPrincipal(w, req); !ok {
			return
		}
		if _, err := creativeTeamQuery(req); err != nil {
			fail(w, req, err)
			return
		}
		check, err := s.Gateway.CheckChannelTransport(req.Context(), chi.URLParam(req, "channelID"))
		if err != nil {
			fail(w, req, domain.E("invalid_argument", err.Error()))
			return
		}
		respond(w, 200, check)
	})
	r.Get("/developer/models/channel-keys", func(w http.ResponseWriter, req *http.Request) {
		if _, ok := modelMetadataPrincipal(w, req); !ok {
			return
		}
		if _, err := creativeTeamQuery(req); err != nil {
			fail(w, req, err)
			return
		}
		respond(w, 200, channelKeysView{Slots: gateway.ListChannelKeySlots()})
	})
	r.Put("/developer/models/channel-keys", func(w http.ResponseWriter, req *http.Request) {
		if _, ok := modelMetadataPrincipal(w, req); !ok {
			return
		}
		var in channelKeysPutBody
		if err := decodeCreativeTeam(w, req, &in); err != nil {
			fail(w, req, err)
			return
		}
		slots, err := gateway.ApplyChannelKeyUpdates(in.Updates)
		if err != nil {
			fail(w, req, domain.E("invalid_argument", err.Error()))
			return
		}
		if s.Gateway != nil {
			s.Gateway.ReloadChannelKeysFromEnv()
		}
		respond(w, 200, channelKeysView{Slots: slots})
	})
}
