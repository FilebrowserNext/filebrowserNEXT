package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/filebrowser/filebrowser/v2/files"
	"github.com/filebrowser/filebrowser/v2/settings"
)

func init() {
	rootCmd.AddCommand(sourcesCmd)
	sourcesCmd.AddCommand(sourcesLsCmd, sourcesAddCmd, sourcesRmCmd)
	sourcesAddCmd.Flags().Bool("readOnly", false, "forbid any change inside this source")
}

var sourcesCmd = &cobra.Command{
	Use:   "sources",
	Short: "Sources management utility",
	Long: `Sources are directories outside a user's scope, shown as folders at the top
of their files. Declare them here, then grant them with "users update --sources"
or in the user settings of the web interface.`,
	Args: cobra.NoArgs,
}

var sourcesLsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List the sources",
	Args:  cobra.NoArgs,
	RunE: withStore(func(_ *cobra.Command, _ []string, st *store) error {
		s, err := st.Settings.Get()
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "Name\tPath\tRead only")
		for _, source := range s.Sources {
			fmt.Fprintf(w, "%s\t%s\t%t\n", source.Name, source.Path, source.ReadOnly)
		}
		return w.Flush()
	}, storeOptions{}),
}

var sourcesAddCmd = &cobra.Command{
	Use:   "add <name> <path>",
	Short: "Declare a source",
	Args:  cobra.ExactArgs(2),
	RunE: withStore(func(cmd *cobra.Command, args []string, st *store) error {
		readOnly, err := cmd.Flags().GetBool("readOnly")
		if err != nil {
			return err
		}
		name := args[0]
		if !settings.ValidSourceName(name) {
			return errors.New("a source name starts with a letter or a digit and holds letters, digits, spaces, dots, dashes or underscores")
		}
		path, err := filepath.Abs(args[1])
		if err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", path)
		}
		s, err := st.Settings.Get()
		if err != nil {
			return err
		}
		if s.CheckSources([]string{name}) == nil {
			return fmt.Errorf("source %q already exists", name)
		}
		for _, other := range s.Sources {
			if files.Overlap(other.Path, path) {
				return fmt.Errorf("%s overlaps the source %q", path, other.Name)
			}
		}
		// Nothing left over from an earlier source of this name comes back.
		if err := withdrawSource(st, name); err != nil {
			return err
		}
		s.Sources = append(s.Sources, settings.Source{
			Name:            name,
			Path:            path,
			ReadOnly:        readOnly,
			CaseInsensitive: files.SourceCaseInsensitive(path),
		})
		return st.Settings.Save(s)
	}, storeOptions{}),
}

var sourcesRmCmd = &cobra.Command{
	Use:   "rm <name>",
	Short: "Remove a source and withdraw it from every user",
	Args:  cobra.ExactArgs(1),
	RunE: withStore(func(_ *cobra.Command, args []string, st *store) error {
		name := args[0]
		s, err := st.Settings.Get()
		if err != nil {
			return err
		}
		if err := s.CheckSources([]string{name}); err != nil {
			return err
		}
		// Grants go first: a source declared again under the same name must not
		// be handed back to anyone.
		if err := withdrawSource(st, name); err != nil {
			return err
		}
		s.Sources = slices.DeleteFunc(s.Sources, func(source settings.Source) bool { return source.Name == name })
		return st.Settings.Save(s)
	}, storeOptions{}),
}

// withdrawSource removes every grant of name and every share link into it.
func withdrawSource(st *store, name string) error {
	all, err := st.Users.Gets("", false)
	if err != nil {
		return err
	}
	for _, user := range all {
		if slices.Contains(user.Sources, name) {
			user.Sources = slices.DeleteFunc(user.Sources, func(n string) bool { return n == name })
			if err := st.Users.Update(user, "Sources"); err != nil {
				return err
			}
		}
	}
	links, err := st.Share.All()
	if err != nil {
		return err
	}
	for _, link := range links {
		if link.Source == name {
			if err := st.Share.Delete(link.Hash); err != nil {
				return err
			}
		}
	}
	return nil
}
