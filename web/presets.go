package web

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"scout/web/job"
	"scout/web/views"
)

func (server *Server) triggerPreset(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8*1024)
	var input struct {
		ID string `json:"id"`
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		decoder := json.NewDecoder(r.Body)
		if err := decoder.Decode(&input); err != nil {
			http.Error(w, "Unable to read the preset id.", http.StatusBadRequest)
			return
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			http.Error(w, "Submit exactly one preset id.", http.StatusBadRequest)
			return
		}
	} else {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Unable to read the preset id.", http.StatusBadRequest)
			return
		}
		input.ID = r.FormValue("id")
	}
	if input.ID == "" {
		http.Error(w, "Choose a preset.", http.StatusBadRequest)
		return
	}
	for index, item := range server.presets {
		if item.ID != input.ID {
			continue
		}
		crawls := make([]job.Crawl, 0, len(item.Domains))
		messages := make([]string, 0)
		queued := 0
		for _, domain := range item.Domains {
			address, valid := normaliseURL(domain)
			if !valid {
				messages = append(messages, domain+": Enter an HTTP or HTTPS address.")
				continue
			}
			crawl, _, message := server.queueCrawl(r, address, false, false)
			if crawl.ID != "" {
				crawls = append(crawls, crawl)
			}
			if message != "" {
				messages = append(messages, domain+": "+message)
			} else {
				queued++
			}
		}
		status := http.StatusAccepted
		if len(messages) > 0 {
			status = http.StatusMultiStatus
			if queued == 0 {
				status = http.StatusUnprocessableEntity
			}
		}
		if r.Header.Get("HX-Request") != "true" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			if err := json.NewEncoder(w).Encode(map[string]any{"id": item.ID, "queued": queued, "failed": len(messages), "errors": messages}); err != nil {
				server.logger.Error("encode preset outcome", "error", err)
			}
			return
		}
		w.Header().Set("HX-Retarget", "#preset-form-"+strconv.Itoa(index)+" .form-errors")
		server.render(w, r, status, views.PresetCrawlResponse(crawls, messages))
		return
	}
	http.Error(w, "Preset not found.", http.StatusNotFound)
}
