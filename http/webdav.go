package fbhttp

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	gopath "path"
	"strings"
	"sync"

	"golang.org/x/net/webdav"

	"github.com/filebrowser/filebrowser/v2/fileutils"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"

	fbAuth "github.com/filebrowser/filebrowser/v2/auth"
	"github.com/filebrowser/filebrowser/v2/users"
)

const webdavPrefix = "/dav"

type webdavLockPool struct {
	mu    sync.Mutex
	locks map[uint]webdav.LockSystem
}

func newWebDAVLockPool() *webdavLockPool {
	return &webdavLockPool{locks: make(map[uint]webdav.LockSystem)}
}

func (p *webdavLockPool) forUser(userID uint) webdav.LockSystem {
	p.mu.Lock()
	defer p.mu.Unlock()
	ls, ok := p.locks[userID]
	if !ok {
		ls = webdav.NewMemLS()
		p.locks[userID] = ls
	}
	return ls
}

func newWebDAVHandler() *webdavLockPool {
	return newWebDAVLockPool()
}

func (d *data) canWrite() bool {
	return d.tokenScopes == nil || hasScope(d.tokenScopes, tokenScopeWrite, tokenScopeAdmin)
}

func (d *data) canRead() bool {
	return d.tokenScopes == nil || hasScope(d.tokenScopes, tokenScopeRead, tokenScopeWrite, tokenScopeAdmin)
}

func authenticateWebDAV(r *http.Request, d *data) (int, error) {
	// 1. Long-lived API token via Bearer header.
	if bearer := extractBearerToken(r); isAPIToken(bearer) {
		apiToken, err := resolveAPIToken(d, bearer)
		if err != nil {
			webdavFailLimiter.allow(clientIP(r))
			return http.StatusUnauthorized, nil
		}
		user, err := d.store.Users.Get(d.server.Root, d.server.FollowExternalSymlinks, apiToken.UserID)
		if err != nil {
			webdavFailLimiter.allow(clientIP(r))
			return http.StatusUnauthorized, nil
		}
		d.user = user
		d.apiTokenID = apiToken.ID
		d.tokenScopes = apiToken.Scopes
		touchAPIToken(d, apiToken)
		return 0, nil
	}

	// 2. HTTP Basic Auth: password may be an API token OR the user's password
	// (password auth is disallowed when MFA is enabled on the account).
	username, password, ok := r.BasicAuth()
	if !ok || username == "" || password == "" {
		return http.StatusUnauthorized, nil
	}

	if isAPIToken(password) {
		apiToken, err := resolveAPIToken(d, password)
		if err != nil {
			webdavFailLimiter.allow(clientIP(r))
			return http.StatusUnauthorized, nil
		}
		user, err := d.store.Users.Get(d.server.Root, d.server.FollowExternalSymlinks, apiToken.UserID)
		if err != nil || !strings.EqualFold(user.Username, username) {
			webdavFailLimiter.allow(clientIP(r))
			return http.StatusUnauthorized, nil
		}
		d.user = user
		d.apiTokenID = apiToken.ID
		d.tokenScopes = apiToken.Scopes
		touchAPIToken(d, apiToken)
		return 0, nil
	}

	if d.settings.AuthMethod != fbAuth.MethodJSONAuth {
		webdavFailLimiter.allow(clientIP(r))
		return http.StatusUnauthorized, nil
	}

	user, err := d.store.Users.Get(d.server.Root, d.server.FollowExternalSymlinks, username)
	if err != nil || !users.CheckPwd(password, user.Password) {
		webdavFailLimiter.allow(clientIP(r))
		return http.StatusUnauthorized, nil
	}

	// Refuse password-only WebDAV access if the user enrolled MFA; they must
	// create an API token instead so MFA cannot be bypassed.
	record, err := loadMFA(d, user.ID)
	if err != nil {
		return http.StatusInternalServerError, err
	}
	if record.TOTPSecret != "" || len(record.Credentials) > 0 {
		webdavFailLimiter.allow(clientIP(r))
		return http.StatusUnauthorized, nil
	}

	d.user = user
	return 0, nil
}

func webdavHandler(locks *webdavLockPool) handleFunc {
	return func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
		if webdavFailLimiter.isBlocked(clientIP(r)) {
			return http.StatusTooManyRequests, nil
		}

		status, err := authenticateWebDAV(r, d)
		if status != 0 {
			if status == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Basic realm="File Browser Next WebDAV"`)
			}
			return status, err
		}

		if !d.canRead() {
			return http.StatusForbidden, nil
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, "PROPFIND":
		default:
			if !d.canWrite() {
				return http.StatusForbidden, nil
			}
		}

		canonicalizeRequestPath(r)
		// Normalize /dav to /dav/ so webdav.Handler matches Prefix reliably.
		if r.URL.Path == webdavPrefix {
			r.URL.Path = webdavPrefix + "/"
		}
		prefix := webdavPrefix
		// When deployed under a subpath (--baseURL=/files), restore BaseURL on
		// r.URL.Path and set it on webdav.Handler.Prefix so PROPFIND <D:href>,
		// MOVE and COPY Destination all match the client-visible URL.
		if d.server.BaseURL != "" && d.server.BaseURL != "/" {
			prefix = d.server.BaseURL + webdavPrefix
			r.URL.Path = d.server.BaseURL + r.URL.Path
		}
		action, target := requestAction(r.Method, webdavPrefix, strings.TrimPrefix(r.URL.Path, prefix))
		d.track(r, d.user.ID, d.user.Username, action, target)

		perReq := &webdav.Handler{
			Prefix:     prefix,
			FileSystem: &scopedWebDAVFS{d: d},
			LockSystem: locks.forUser(d.user.ID),
		}
		perReq.ServeHTTP(w, r)
		return 0, nil
	}
}

type scopedWebDAVFS struct {
	d *data
}

func (s *scopedWebDAVFS) cleanAllowed(name string) (string, error) {
	p := slashClean(name)
	if !s.d.CheckRules(p) {
		return "", os.ErrPermission
	}
	return p, nil
}

func (s *scopedWebDAVFS) Mkdir(_ context.Context, name string, perm os.FileMode) error {
	if !s.d.canWrite() || !s.d.user.Perm.Create {
		return os.ErrPermission
	}
	p, err := s.cleanAllowed(name)
	if err != nil {
		return err
	}
	return s.d.user.Fs.Mkdir(p, perm)
}

func (s *scopedWebDAVFS) OpenFile(_ context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	p, err := s.cleanAllowed(name)
	if err != nil {
		return nil, err
	}

	isWrite := flag&(os.O_WRONLY|os.O_RDWR|os.O_APPEND|os.O_TRUNC|os.O_CREATE) != 0
	if isWrite {
		if !s.d.canWrite() {
			return nil, os.ErrPermission
		}
		_, statErr := s.d.user.Fs.Stat(p)
		switch {
		case errors.Is(statErr, os.ErrNotExist) || errors.Is(statErr, fs.ErrNotExist):
			if !s.d.user.Perm.Create {
				return nil, os.ErrPermission
			}
		case statErr == nil:
			if !s.d.user.Perm.Modify {
				return nil, os.ErrPermission
			}
		default:
			return nil, statErr
		}
	} else {
		info, statErr := s.d.user.Fs.Stat(p)
		if statErr != nil {
			return nil, statErr
		}
		if !info.IsDir() && !s.d.user.Perm.Download {
			return nil, os.ErrPermission
		}
	}

	f, err := s.d.user.Fs.OpenFile(p, flag, perm)
	if err != nil {
		return nil, err
	}
	return &scopedWebDAVFile{File: f, d: s.d, dirPath: p}, nil
}

func (s *scopedWebDAVFS) RemoveAll(_ context.Context, name string) error {
	if !s.d.canWrite() || !s.d.user.Perm.Delete {
		return os.ErrPermission
	}
	p, err := s.cleanAllowed(name)
	if err != nil {
		return err
	}
	if p == "/" {
		return os.ErrPermission
	}
	if err := checkDescendants(s.d, p, ""); err != nil {
		return os.ErrPermission
	}
	return s.d.user.Fs.RemoveAll(p)
}

func (s *scopedWebDAVFS) Rename(_ context.Context, oldName, newName string) error {
	if !s.d.canWrite() || !s.d.user.Perm.Rename {
		return os.ErrPermission
	}
	oldP, err := s.cleanAllowed(oldName)
	if err != nil {
		return err
	}
	newP, err := s.cleanAllowed(newName)
	if err != nil {
		return err
	}
	if oldP == "/" || newP == "/" {
		return os.ErrPermission
	}
	if err := checkDescendants(s.d, oldP, newP); err != nil {
		return os.ErrPermission
	}
	err = s.d.user.Fs.Rename(oldP, newP)
	// Moving between two sources copies then deletes, and needs both rights.
	if errors.Is(err, fberrors.ErrCrossSource) && s.d.user.Perm.Create && s.d.user.Perm.Delete {
		return fileutils.MoveFile(s.d.user.Fs, oldP, newP, s.d.settings.FileMode, s.d.settings.DirMode)
	}
	return err
}

func (s *scopedWebDAVFS) Stat(_ context.Context, name string) (os.FileInfo, error) {
	p, err := s.cleanAllowed(name)
	if err != nil {
		return nil, err
	}
	return s.d.user.Fs.Stat(p)
}

type scopedWebDAVFile struct {
	webdav.File
	d       *data
	dirPath string
}

func (f *scopedWebDAVFile) Readdir(count int) ([]fs.FileInfo, error) {
	entries, err := f.File.Readdir(count)
	if len(entries) == 0 {
		return entries, err
	}
	filtered := make([]fs.FileInfo, 0, len(entries))
	for _, entry := range entries {
		childPath := gopath.Join(f.dirPath, entry.Name())
		if f.d.Check(childPath) {
			filtered = append(filtered, entry)
		}
	}
	return filtered, err
}
