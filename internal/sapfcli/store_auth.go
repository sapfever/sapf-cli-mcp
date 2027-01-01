// SPDX-License-Identifier: Apache-2.0

package sapfcli

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/sapfever/sapf-cli-mcp/internal/sapfcli/internal/session"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var storeAuthCmd = &cobra.Command{
	Use:          "auth",
	Short:        "Authentication commands for tool store (experimental)",
	Long:         "Manage authentication for sapf-cli store commands",
	SilenceUsage: true,
}

var storeLoginCmd = &cobra.Command{
	Use:          "login [--email EMAIL]",
	Short:        "Login to tool store",
	Long:         "Authenticate with sapf-cli store to publish and download tools",
	RunE:         runStoreLogin,
	SilenceUsage: true,
}

var storeLogoutCmd = &cobra.Command{
	Use:          "logout",
	Short:        "Logout from tool store",
	Long:         "Delete stored session credentials",
	RunE:         runStoreLogout,
	SilenceUsage: true,
}

var storeWhoamiCmd = &cobra.Command{
	Use:          "whoami",
	Short:        "Show current logged in user",
	Long:         "Display information about the currently authenticated user",
	RunE:         runStoreWhoami,
	SilenceUsage: true,
}

var loginEmail string

func init() {
	storeAuthCmd.AddCommand(storeLoginCmd)
	storeAuthCmd.AddCommand(storeLogoutCmd)
	storeAuthCmd.AddCommand(storeWhoamiCmd)

	storeLoginCmd.Flags().StringVar(&loginEmail, "email", "", "Email address")
}

func runStoreLogin(cmd *cobra.Command, args []string) error {
	// A typed password is not accepted by default: browser (device-code)
	// sign-in is not available yet. Headless use: SAPF_STORE_TOKEN.
	if os.Getenv(passwordLoginGate) != "1" {
		return &cliError{msg: "signing in from the command line is not available yet: create an account and buy tools at https://app.sapfever.com (a token in SAPF_STORE_TOKEN works)"}
	}
	// Prompt for email if not provided
	if loginEmail == "" {
		reader := bufio.NewReader(os.Stdin)
		fmt.Print("Email: ")
		email, err := reader.ReadString('\n')
		if err != nil {
			return fmt.Errorf("failed to read email: %w", err)
		}
		loginEmail = strings.TrimSpace(email)
	}

	// Prompt for password (hidden)
	fmt.Print("Password: ")
	passwordBytes, err := term.ReadPassword(int(syscall.Stdin))
	fmt.Println() // New line after password input
	if err != nil {
		return fmt.Errorf("failed to read password: %w", err)
	}
	password := string(passwordBytes)

	// Call login API
	apiURL := getAPIBaseURL() + "/api/store/auth/login"
	reqBody, _ := json.Marshal(map[string]string{
		"email":    loginEmail,
		"password": password,
	})

	resp, err := storeHTTPClient().Post(apiURL, "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return fmt.Errorf("login request failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		// Try to parse JSON error response
		var errResp struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(body, &errResp); err == nil && errResp.Error != "" {
			return fmt.Errorf("login failed: %s", errResp.Error)
		}
		return fmt.Errorf("login failed: %s", string(body))
	}

	// Parse response
	var loginResp struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
		User      struct {
			Email  string `json:"email"`
			UserID int    `json:"user_id"`
		} `json:"user"`
	}

	err = json.Unmarshal(body, &loginResp)
	if err != nil {
		return fmt.Errorf("failed to parse login response: %w", err)
	}

	// Save session with the API URL used for login
	apiBaseURL := getDefaultAPIBaseURL()
	sess := &session.Session{
		Token:      loginResp.Token,
		ExpiresAt:  loginResp.ExpiresAt,
		Email:      loginResp.User.Email,
		UserID:     loginResp.User.UserID,
		APIBaseURL: apiBaseURL,
	}

	err = session.SaveSession(sess)
	if err != nil {
		return fmt.Errorf("failed to save session: %w", err)
	}

	sessionPath, _ := session.GetConfigFilePath()
	fmt.Printf("✓ Logged in as %s\n", loginResp.User.Email)
	fmt.Printf("Session saved to: %s\n", sessionPath)
	fmt.Printf("Session expires: %s\n", loginResp.ExpiresAt.Format(time.RFC3339))

	return nil
}

func runStoreLogout(cmd *cobra.Command, args []string) error {
	err := session.DeleteSession()
	if err != nil {
		return err
	}

	fmt.Println("✓ Logged out successfully")
	return nil
}

func runStoreWhoami(cmd *cobra.Command, args []string) error {
	sess, err := loadStoreSession()
	if err != nil {
		return err
	}

	if strings.TrimSpace(os.Getenv("SAPF_STORE_TOKEN")) != "" {
		fmt.Println("Using the token from SAPF_STORE_TOKEN (the store profile is not read).")
		return nil
	}
	fmt.Printf("Logged in as: %s\n", sess.Email)
	if sess.UserID != 0 {
		fmt.Printf("User ID: %d\n", sess.UserID)
	}
	fmt.Printf("Session expires: %s\n", sess.ExpiresAt.Format(time.RFC3339))

	return nil
}

// getAPIBaseURL returns the API base URL, preferring the session URL if logged in
func getAPIBaseURL() string {
	// Check environment variable first (highest priority for testing/override)
	if url := os.Getenv("SAPF_API_URL"); url != "" {
		return url
	}

	// Try to get URL from existing session (use same server we logged into)
	sess, err := session.LoadSession()
	if err == nil && sess.APIBaseURL != "" {
		return sess.APIBaseURL
	}

	// Fall back to default
	return getDefaultAPIBaseURL()
}

// getDefaultAPIBaseURL returns the store URL used when SAPF_API_URL is not set:
// https://app.sapfever.com unless a distributor set defaultStoreURL at build time.
func getDefaultAPIBaseURL() string {
	if url := os.Getenv("SAPF_API_URL"); url != "" {
		return url
	}
	return defaultStoreURL
}
