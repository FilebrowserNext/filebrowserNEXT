package fbhttp

import (
	"context"
	"io/fs"
	"log"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/spf13/afero"

	"github.com/filebrowser/filebrowser/v2/files"
	"github.com/filebrowser/filebrowser/v2/search"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage"
)

type modifyRequest struct {
	What            string   `json:"what"`             // Answer to: what data type?
	Which           []string `json:"which"`            // Answer to: which fields?
	CurrentPassword string   `json:"current_password"` // Answer to: user logged password
}

func NewHandler(
	imgSvc ImgService,
	fileCache FileCache,
	uploadCache UploadCache,
	store *storage.Storage,
	server *settings.Server,
	assetsFs fs.FS,
) (http.Handler, error) {
	server.Clean()
	warnLegacyCaptcha(store)
	server.CaseInsensitiveFs = files.CaseInsensitive(afero.NewOsFs(), server.Root)

	r := mux.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", `default-src 'self'; style-src 'unsafe-inline';`)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
			w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
			w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
			next.ServeHTTP(w, r)
		})
	})

	var searchIndex *search.Index
	if server.EnableSearchIndex || server.CacheFolderSizes {
		idx, err := search.NewIndex(server.Root)
		if err != nil {
			log.Printf("[WARN] failed to initialize search index: %v", err)
		} else if err := idx.Start(context.Background()); err != nil {
			log.Printf("[WARN] failed to start search index: %v", err)
		} else {
			searchIndex = idx
		}
	}

	index, static := getStaticHandlers(store, server, assetsFs, searchIndex)

	monkey := func(fn handleFunc, prefix string) http.Handler {
		return handle(fn, prefix, store, server, searchIndex)
	}

	r.HandleFunc("/health", healthHandler)
	r.PathPrefix("/static").Handler(static)
	r.NotFoundHandler = index

	api := r.PathPrefix("/api").Subrouter()

	tokenExpirationTime := server.GetTokenExpirationTime(DefaultTokenExpirationTime)
	oidcRT := newOIDCRuntime()
	api.Handle("/login", monkey(loginHandler(tokenExpirationTime), "")).Methods("POST")
	api.Handle("/auth/oidc/login", monkey(oidcLoginHandler(oidcRT), "")).Methods("GET")
	api.Handle("/auth/oidc/callback", monkey(oidcCallbackHandler(oidcRT), "")).Methods("GET")
	api.Handle("/auth/oidc/exchange", monkey(oidcExchangeHandler(oidcRT, tokenExpirationTime), "")).Methods("POST")
	api.Handle("/login/mfa/totp", monkey(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
		return completeTOTPLogin(w, r, d, tokenExpirationTime)
	}, "")).Methods("POST")
	api.Handle("/login/mfa/passkey/begin", monkey(passkeyLoginBegin, "")).Methods("POST")
	api.Handle("/login/mfa/passkey", monkey(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
		return completePasskeyLogin(w, r, d, tokenExpirationTime)
	}, "")).Methods("POST")
	api.Handle("/signup", monkey(signupHandler, ""))
	api.Handle("/captcha/challenge", monkey(captchaChallengeHandler, "")).Methods("GET")
	api.Handle("/renew", monkey(renewHandler(tokenExpirationTime), ""))
	api.Handle("/logout", monkey(logoutHandler, "")).Methods("POST")
	api.Handle("/mfa", monkey(withUser(mfaStatusHandler), "")).Methods("GET")
	api.Handle("/mfa/totp", monkey(withSessionUser(totpBeginHandler), "")).Methods("POST")
	api.Handle("/mfa/totp/confirm", monkey(withSessionUser(totpConfirmHandler), "")).Methods("POST")
	api.Handle("/mfa/totp", monkey(withSessionUser(mfaDeleteTOTPHandler), "")).Methods("DELETE")
	api.Handle("/mfa/passkey", monkey(withSessionUser(passkeyBeginHandler), "")).Methods("POST")
	api.Handle("/mfa/passkey/confirm", monkey(withSessionUser(passkeyFinishHandler), "")).Methods("POST")
	api.Handle("/mfa/passkey", monkey(withSessionUser(mfaDeletePasskeyHandler), "")).Methods("DELETE")

	api.Handle("/tokens", monkey(tokensListHandler, "")).Methods("GET")
	api.Handle("/tokens", monkey(tokensCreateHandler, "")).Methods("POST")
	api.Handle("/tokens/{id:[a-fA-F0-9]+}", monkey(tokensDeleteHandler, "")).Methods("DELETE")

	davHandler := newWebDAVHandler()
	r.Handle("/dav", monkey(webdavHandler(davHandler), ""))
	r.PathPrefix("/dav/").Handler(monkey(webdavHandler(davHandler), ""))

	users := api.PathPrefix("/users").Subrouter()
	users.Handle("", monkey(usersGetHandler, "")).Methods("GET")
	users.Handle("", monkey(userPostHandler, "")).Methods("POST")
	users.Handle("/{id:[0-9]+}", monkey(userPutHandler, "")).Methods("PUT")
	users.Handle("/{id:[0-9]+}", monkey(userGetHandler, "")).Methods("GET")
	users.Handle("/{id:[0-9]+}", monkey(userDeleteHandler, "")).Methods("DELETE")

	api.PathPrefix("/resources/recursive").Handler(monkey(resourceGetRecursiveHandler, "/api/resources/recursive")).Methods("GET")
	api.PathPrefix("/resources").Handler(monkey(resourceGetHandler, "/api/resources")).Methods("GET")
	api.PathPrefix("/resources").Handler(monkey(resourceDeleteHandler(fileCache), "/api/resources")).Methods("DELETE")
	api.PathPrefix("/resources").Handler(monkey(resourcePostHandler(fileCache), "/api/resources")).Methods("POST")
	api.PathPrefix("/resources").Handler(monkey(resourcePutHandler, "/api/resources")).Methods("PUT")
	api.PathPrefix("/resources").Handler(monkey(resourcePatchHandler(fileCache), "/api/resources")).Methods("PATCH")

	api.PathPrefix("/tus").Handler(monkey(tusPostHandler(uploadCache), "/api/tus")).Methods("POST")
	api.PathPrefix("/tus").Handler(monkey(tusHeadHandler(uploadCache), "/api/tus")).Methods("HEAD", "GET")
	api.PathPrefix("/tus").Handler(monkey(tusPatchHandler(uploadCache), "/api/tus")).Methods("PATCH")
	api.PathPrefix("/tus").Handler(monkey(tusDeleteHandler(uploadCache), "/api/tus")).Methods("DELETE")

	api.PathPrefix("/usage").Handler(monkey(diskUsage, "/api/usage")).Methods("GET")

	api.Handle("/shares", monkey(shareListHandler, "")).Methods("GET")
	api.PathPrefix("/share").Handler(monkey(shareGetsHandler, "/api/share")).Methods("GET")
	api.PathPrefix("/share").Handler(monkey(sharePostHandler, "/api/share")).Methods("POST")
	api.PathPrefix("/share").Handler(monkey(shareDeleteHandler, "/api/share")).Methods("DELETE")

	api.Handle("/favorites", monkey(favoritesGetHandler, "")).Methods("GET")
	api.Handle("/favorites", monkey(favoritesChange, "")).Methods("POST", "DELETE")

	api.Handle("/sources", monkey(sourcesGetHandler, "")).Methods("GET")

	api.Handle("/activity", monkey(activityGetHandler, "")).Methods("GET")

	api.Handle("/settings", monkey(settingsGetHandler, "")).Methods("GET")
	api.Handle("/settings", monkey(settingsPutHandler, "")).Methods("PUT")

	api.PathPrefix("/raw").Handler(monkey(rawHandler, "/api/raw")).Methods("GET")
	api.PathPrefix("/preview/{size}/{path:.*}").
		Handler(monkey(previewHandler(imgSvc, fileCache, server.EnableThumbnails, server.ResizePreview), "/api/preview")).Methods("GET")
	api.PathPrefix("/command").Handler(monkey(commandsHandler, "/api/command")).Methods("GET")
	api.PathPrefix("/search").Handler(monkey(searchHandler, "/api/search")).Methods("GET")
	api.PathPrefix("/subtitle").Handler(monkey(subtitleHandler, "/api/subtitle")).Methods("GET")

	public := api.PathPrefix("/public").Subrouter()
	public.PathPrefix("/dl").Handler(monkey(publicDlHandler, "/api/public/dl/")).Methods("GET")
	public.PathPrefix("/share").Handler(monkey(publicShareHandler, "/api/public/share/")).Methods("GET")

	return stripPrefix(server.BaseURL, r), nil
}
