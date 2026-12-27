package fbhttp

import "net/http"

type sourceInfo struct {
	Name     string `json:"name"`
	ReadOnly bool   `json:"readOnly"`
}

// sourcesGetHandler lists the sources an administrator can grant. Server paths
// stay out of the API.
var sourcesGetHandler = withAdmin(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	sources := []sourceInfo{}
	for _, source := range d.settings.Sources {
		sources = append(sources, sourceInfo{Name: source.Name, ReadOnly: source.ReadOnly})
	}
	return renderJSON(w, r, sources)
})
