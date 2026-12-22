package cmd

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/filebrowser/filebrowser/v2/storage"
)

func init() {
	rootCmd.AddCommand(tokensCmd)
	tokensCmd.AddCommand(tokensLsCmd)
	tokensCmd.AddCommand(tokensCreateCmd)
	tokensCmd.AddCommand(tokensRmCmd)

	tokensLsCmd.Flags().StringP("username", "u", "", "username or ID to list tokens for")
	_ = tokensLsCmd.MarkFlagRequired("username")

	tokensCreateCmd.Flags().StringP("username", "u", "", "username or ID owning the token")
	tokensCreateCmd.Flags().StringP("name", "n", "", "label for the token")
	tokensCreateCmd.Flags().StringSliceP("scopes", "s", []string{storage.APITokenScopeRead, storage.APITokenScopeWrite}, "comma-separated scopes (read,write,admin)")
	tokensCreateCmd.Flags().Int("expires-in-days", 0, "expiration in days (0 = never)")
	_ = tokensCreateCmd.MarkFlagRequired("username")
	_ = tokensCreateCmd.MarkFlagRequired("name")
}

var tokensCmd = &cobra.Command{
	Use:   "tokens",
	Short: "API tokens management utility",
	Long:  `Manage long-lived API tokens used for automation scripts and WebDAV clients.`,
	Args:  cobra.NoArgs,
}

var tokensLsCmd = &cobra.Command{
	Use:   "ls",
	Short: "List API tokens for a user",
	Args:  cobra.NoArgs,
	RunE: withStore(func(cmd *cobra.Command, _ []string, st *store) error {
		target, err := cmd.Flags().GetString("username")
		if err != nil {
			return err
		}
		username, id := parseUsernameOrID(target)
		var key any = username
		if username == "" {
			key = id
		}
		u, err := st.Users.Get("", false, key)
		if err != nil {
			return err
		}
		tokens, err := st.APITokens.ListByUser(u.ID)
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tName\tPrefix\tScopes\tCreated\tExpires\tLastUsed")
		for _, tok := range tokens {
			expires := "never"
			if tok.ExpiresAt != nil {
				expires = tok.ExpiresAt.UTC().Format(time.RFC3339)
			}
			lastUsed := "never"
			if tok.LastUsedAt != nil {
				lastUsed = tok.LastUsedAt.UTC().Format(time.RFC3339)
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
				tok.ID,
				sanitizeTerminalText(tok.Name),
				tok.Prefix,
				strings.Join(tok.Scopes, ","),
				tok.CreatedAt.UTC().Format(time.RFC3339),
				expires,
				lastUsed,
			)
		}
		return w.Flush()
	}, storeOptions{}),
}

func sanitizeTerminalText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

var tokensCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a long-lived API token for a user",
	Args:  cobra.NoArgs,
	RunE: withStore(func(cmd *cobra.Command, _ []string, st *store) error {
		target, err := cmd.Flags().GetString("username")
		if err != nil {
			return err
		}
		name, err := cmd.Flags().GetString("name")
		if err != nil {
			return err
		}
		name = strings.TrimSpace(name)
		if name == "" || len(name) > 100 {
			return errors.New("token name must be between 1 and 100 characters")
		}
		rawScopes, err := cmd.Flags().GetStringSlice("scopes")
		if err != nil {
			return err
		}
		days, err := cmd.Flags().GetInt("expires-in-days")
		if err != nil {
			return err
		}
		if days < 0 || days > 3650 {
			return errors.New("expires-in-days must be between 0 and 3650")
		}

		username, id := parseUsernameOrID(target)
		var key any = username
		if username == "" {
			key = id
		}
		u, err := st.Users.Get("", false, key)
		if err != nil {
			return err
		}
		scopes, ok := storage.NormalizeAPITokenScopes(rawScopes, u.Perm.Admin)
		if !ok {
			return errors.New("invalid scopes (allowed: read, write, admin for admin users)")
		}

		idBytes := make([]byte, 16)
		if _, err := rand.Read(idBytes); err != nil {
			return err
		}
		raw, hash, prefix, err := storage.GenerateAPIToken()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		var expiresAt *time.Time
		if days > 0 {
			exp := now.Add(time.Duration(days) * 24 * time.Hour).UTC()
			expiresAt = &exp
		}
		record := &storage.APIToken{
			ID:        hex.EncodeToString(idBytes),
			UserID:    u.ID,
			Name:      name,
			TokenHash: hash,
			Prefix:    prefix,
			Scopes:    scopes,
			CreatedAt: now,
			ExpiresAt: expiresAt,
		}
		if err := st.APITokens.Create(record); err != nil {
			return err
		}
		fmt.Printf("ID: %s\nToken (shown once): %s\n", record.ID, raw)
		return nil
	}, storeOptions{}),
}

var tokensRmCmd = &cobra.Command{
	Use:   "rm <id>",
	Short: "Revoke and delete an API token by ID",
	Args:  cobra.ExactArgs(1),
	RunE: withStore(func(_ *cobra.Command, args []string, st *store) error {
		id := args[0]
		if _, err := st.APITokens.GetByID(id); err != nil {
			return err
		}
		if err := st.APITokens.Delete(id); err != nil {
			return err
		}
		fmt.Println("Token revoked:", id)
		return nil
	}, storeOptions{}),
}
