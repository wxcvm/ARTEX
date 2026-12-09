package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/report"
)

func (s *Server) registerReportTemplates(mux *apiMux) {
	const base = "/api/report/templates"
	s.handleAuth(mux, "GET "+base, s.listReportTemplates)
	s.handleAuth(mux, "POST "+base, s.saveReportTemplate)
	s.handleAuth(mux, "PUT "+base+"/{template}", s.saveReportTemplate)
	s.handleAuth(mux, "DELETE "+base+"/{template}", s.deleteReportTemplate)
	s.handleAuth(mux, "PUT "+base+"/{template}/logo", s.updateReportTemplateLogo)
	s.handleAuth(mux, "DELETE "+base+"/{template}/logo", s.updateReportTemplateLogo)
}
func (s *Server) listReportTemplates(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	items, err := pg.ListReportTemplates(r.Context())
	if err != nil {
		writeErr(w, 500, "could not list report templates")
		return
	}
	writeJSON(w, 200, items)
}
func validReportTemplate(t *db.ReportTemplate) bool {
	for _, p := range []*string{&t.Name, &t.Brand, &t.CoverTitle, &t.Subtitle, &t.PreparedFor, &t.Author, &t.Confidentiality, &t.Footer} {
		*p = strings.TrimSpace(*p)
		if len(*p) > 4096 || strings.ContainsRune(*p, 0) {
			return false
		}
		for _, r := range *p {
			if r < 32 && r != '\t' && r != '\n' && r != '\r' {
				return false
			}
		}
	}
	for i := range t.Sections {
		section := &t.Sections[i]
		section.Title = strings.TrimSpace(section.Title)
		section.Body = strings.TrimSpace(section.Body)
		if section.Position != "before" && section.Position != "after" {
			return false
		}
		if section.Title == "" || len(section.Title) > 4096 || section.Body == "" {
			return false
		}
		for _, r := range section.Title + section.Body {
			if r < 32 && r != '\t' && r != '\n' && r != '\r' {
				return false
			}
		}
	}
	if m := t.Metadata; m != nil {
		fields := []*string{&m.Project, &m.Version}
		for i := range m.Personnel {
			p := &m.Personnel[i]
			if strings.TrimSpace(p.Name) == "" {
				return false
			}
			fields = append(fields, &p.Name, &p.Role, &p.Contact)
		}
		for i := range m.Standards {
			fields = append(fields, &m.Standards[i])
		}
		for _, p := range fields {
			*p = strings.TrimSpace(*p)
			if len(*p) > 4096 {
				return false
			}
			for _, r := range *p {
				if r < 32 && r != '\t' && r != '\n' && r != '\r' {
					return false
				}
			}
		}
	}
	return t.Name != ""
}
func (s *Server) saveReportTemplate(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var t db.ReportTemplate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&t); err != nil || !validReportTemplate(&t) {
		writeErr(w, 400, "invalid report template; name and valid custom sections required")
		return
	}
	item, err := pg.SaveReportTemplate(r.Context(), r.PathValue("template"), t)
	if errors.Is(err, db.ErrReportTemplateNotFound) {
		writeErr(w, 404, "report template not found")
		return
	}
	if err != nil {
		writeErr(w, 500, "could not save report template")
		return
	}
	writeJSON(w, 200, item)
}
func (s *Server) deleteReportTemplate(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	err := pg.DeleteReportTemplate(r.Context(), r.PathValue("template"))
	if errors.Is(err, db.ErrReportTemplateNotFound) {
		writeErr(w, 404, "report template not found")
		return
	}
	if err != nil {
		writeErr(w, 500, "could not delete report template")
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *Server) resolveReportTemplate(w http.ResponseWriter, r *http.Request) (*db.ReportTemplate, bool) {
	id := r.URL.Query().Get("template")
	if id == "" {
		return nil, true
	}
	pg := s.pg(w)
	if pg == nil {
		return nil, false
	}
	t, err := pg.GetReportTemplate(r.Context(), id)
	if errors.Is(err, db.ErrReportTemplateNotFound) {
		writeErr(w, 404, "report template not found")
		return nil, false
	}
	if err != nil {
		writeErr(w, 500, "could not read report template")
		return nil, false
	}
	return &t, true
}

func (s *Server) updateReportTemplateLogo(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var logo []byte
	if r.Method == http.MethodPut {
		var err error
		logo, err = io.ReadAll(http.MaxBytesReader(w, r.Body, report.MaxReportLogoBytes))
		if err != nil {
			writeErr(w, 400, "logo exceeds 2 MiB or could not be read")
			return
		}
		if err = report.ValidateReportLogo(logo); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
	}
	item, err := pg.SetReportTemplateLogo(r.Context(), r.PathValue("template"), logo)
	if errors.Is(err, db.ErrReportTemplateNotFound) {
		writeErr(w, 404, "report template not found")
		return
	}
	if err != nil {
		writeErr(w, 500, "could not save report logo")
		return
	}
	writeJSON(w, 200, item)
}
