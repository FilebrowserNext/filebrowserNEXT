package fbhttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"sync"
	"time"

	"github.com/filebrowser/filebrowser/v2/files"
	"github.com/filebrowser/filebrowser/v2/search"
)

const searchPingInterval = 5

var searchHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	response := make(chan map[string]interface{})
	ctx, cancel := context.WithCancelCause(r.Context())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		// Avoid connection timeout
		timeout := time.NewTimer(searchPingInterval * time.Second)
		defer timeout.Stop()
		for {
			var err error
			var infoBytes []byte
			select {
			case info := <-response:
				if info == nil {
					return
				}
				infoBytes, err = json.Marshal(info)
			case <-timeout.C:
				// Send a heartbeat packet
				infoBytes = nil
			case <-ctx.Done():
				return
			}
			if err != nil {
				cancel(err)
				return
			}
			_, err = w.Write(infoBytes)
			if err == nil {
				_, err = w.Write([]byte("\n"))
			}
			if err != nil {
				cancel(err)
				return
			}
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}
	}()
	query := r.URL.Query().Get("query")

	var err error
	if d.server.EnableSearchIndex && d.searchIndex != nil && d.searchIndex.Ready() && !files.Mounted(d.user.Fs) {
		err = d.searchIndex.Search(ctx, d.user.Scope, r.URL.Path, query, d, func(p string, entry search.Entry) error {
			item := map[string]interface{}{
				"dir":  entry.IsDir,
				"path": p,
			}
			if !entry.IsDir || d.server.CacheFolderSizes {
				item["size"] = entry.Size
			}
			select {
			case <-ctx.Done():
			case response <- item:
			}
			return context.Cause(ctx)
		})
	} else {
		err = search.Search(ctx, d.user.Fs, r.URL.Path, query, d, func(p string, f os.FileInfo) error {
			item := map[string]interface{}{
				"dir":  f.IsDir(),
				"path": p,
			}
			if !f.IsDir() {
				item["size"] = f.Size()
			} else if d.server.CacheFolderSizes && d.searchIndex != nil && d.searchIndex.Ready() && !files.Mounted(d.user.Fs) {
				if sz, ok := d.searchIndex.DirSize(d.user.Scope, path.Join(r.URL.Path, p)); ok {
					item["size"] = sz
				}
			}
			select {
			case <-ctx.Done():
			case response <- item:
			}
			return context.Cause(ctx)
		})
	}
	close(response)
	wg.Wait()
	if err == nil {
		err = context.Cause(ctx)
	}
	// ignore cancellation errors from user aborts
	if err != nil && !errors.Is(err, context.Canceled) {
		return http.StatusInternalServerError, err
	}

	return 0, nil
})
