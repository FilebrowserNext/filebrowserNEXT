# Multiple sources

A source is a directory outside a user's scope that appears as a folder at the top of their files. Nothing changes until you declare one: existing installations keep their single root.

## Declare and grant

Sources are declared on the server, never from the web interface, so that a web account cannot expose an arbitrary server directory. Stop the server first, as for any command that writes to the database.

```bash
filebrowser sources add Media /srv/media
filebrowser sources add Archive /mnt/archive --readOnly
filebrowser sources ls
```

Grant them in **Settings → User Management**, or from the command line. `--sources` replaces the whole list:

```bash
filebrowser users update alice --sources Media,Archive
```

`filebrowser sources rm <name>` removes a source and withdraws it from every user. Files are never deleted.

## Rules

- Access rules apply to the path as the user sees it: a rule on `/Media/private` covers that folder inside the `Media` source.
- A source hides a folder of the same name at the top of the user's scope.
- A source folder itself cannot be renamed or deleted, and nothing can be changed inside a read-only source.
- Sharing the top of your files never includes the sources. Share a source, or a folder inside it, explicitly.
- Moving a file from one source to another needs the rename, create and delete permissions.
- Shell commands cannot be run inside a source.
- A source cannot overlap another source. One that overlaps a user's scope is not mounted for that user (the server log says so).
- A share link stops working if the source it pointed into is withdrawn, or if a source now hides the shared folder.

## Limits

- Sources are granted per user. There are no user groups yet.
- For users who have sources, search walks the disk instead of using the search index, and folder sizes are not shown.
- In a container, the source directory must be mounted into the container as well.
