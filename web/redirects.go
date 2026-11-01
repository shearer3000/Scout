package web

import (
	"net/http"
	"net/url"

	"scout/crawler"
	"scout/web/job"
	"scout/web/views"
)

func (server *Server) createRedirectCheck(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 3*crawler.MaxRedirectInputBytes+1024)
	if err := r.ParseForm(); err != nil {
		server.redirectValidationError(w, r, "Unable to read the submitted redirect list (maximum 64 KB).")
		return
	}
	inputs, err := crawler.ParseRedirectInput(r.FormValue("urls"))
	if err != nil {
		server.redirectValidationError(w, r, err.Error())
		return
	}
	server.startRedirectCheck(w, r, inputs, true)
}

func (server *Server) redirectValidationError(w http.ResponseWriter, r *http.Request, message string) {
	w.Header().Set("HX-Retarget", "#redirect-form .form-errors")
	w.Header().Set("HX-Reswap", "innerHTML")
	server.render(w, r, http.StatusUnprocessableEntity, views.FormError(message))
}

func (server *Server) startRedirectCheck(w http.ResponseWriter, r *http.Request, inputs []crawler.RedirectInput, fromForm bool) {
	crawl, status, message := server.queueJob(r, job.Crawl{Kind: job.KindRedirectCheck, RedirectInputs: inputs})
	if message != "" {
		http.Error(w, message, status)
		return
	}
	w.Header().Set("Location", "/crawls/"+url.PathEscape(crawl.ID))
	if fromForm {
		w.Header().Set("HX-Trigger", "redirectCheckQueued")
		server.render(w, r, http.StatusAccepted, views.BatchCrawlResponse([]job.Crawl{crawl}, nil))
	} else {
		server.render(w, r, http.StatusAccepted, views.CreateCrawlResponse(crawl))
	}
}
