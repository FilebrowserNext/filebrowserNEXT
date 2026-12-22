# filebrowser tokens create

Create a long-lived API token for a user

```
filebrowser tokens create [flags]
```

## Options

```
      --expires-in-days int   expiration in days (0 = never)
  -h, --help                  help for create
  -n, --name string           label for the token
  -s, --scopes strings        comma-separated scopes (read,write,admin) (default [read,write])
  -u, --username string       username or ID owning the token
```

## Options inherited from parent commands

```
  -c, --config string     config file path
  -d, --database string   database path (default "./filebrowser.db")
```

## See Also

* [filebrowser tokens](filebrowser-tokens.md)	 - API tokens management utility

