package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/app/Models"
	"github.com/wxccs/tinyurl/global"
	"github.com/wxccs/tinyurl/internal/auth"
)

var userPassword string

var userCmd = &cobra.Command{
	Use:   "user",
	Short: "Manage user accounts",
}

var userAddCmd = &cobra.Command{
	Use:   "add <username>",
	Short: "Create a local user account",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		addUser(args[0])
	},
}

var userBanCmd = &cobra.Command{
	Use:   "ban <username>",
	Short: "Ban a user account and invalidate its sessions",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		setUserBanned(args[0], true)
	},
}

var userUnbanCmd = &cobra.Command{
	Use:   "unban <username>",
	Short: "Unban a user account",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		setUserBanned(args[0], false)
	},
}

var userLinkCmd = &cobra.Command{
	Use:   "link <username> <keycloak-subject>",
	Short: "Manually link a local user account to a Keycloak subject",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		linkUserKeycloak(args[0], args[1])
	},
}

var userUnlinkCmd = &cobra.Command{
	Use:   "unlink <username>",
	Short: "Unlink a local user account from Keycloak",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		unlinkUserKeycloak(args[0])
	},
}

var userListCmd = &cobra.Command{
	Use:   "list",
	Short: "List user accounts",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		listUsers()
	},
}

func init() {
	userAddCmd.Flags().StringVar(&userPassword, "password", "", "password for the new account (if omitted, read from stdin)")
	userCmd.AddCommand(userAddCmd, userBanCmd, userUnbanCmd, userLinkCmd, userUnlinkCmd, userListCmd)
	rootCmd.AddCommand(userCmd)
}

func addUser(rawUsername string) {
	global.InitLogger()
	funcName := "cmd.addUser"

	username := auth.NormalizeUsername(rawUsername)
	if err := auth.ValidateUsername(username); err != nil {
		global.Log.WithField("func", funcName).WithField("username", username).WithError(err).Warn("invalid username")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	password := userPassword
	if password == "" {
		fmt.Fprint(os.Stderr, "Password: ")
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && line == "" {
			global.Log.WithField("func", funcName).WithError(err).Error("failed to read password from stdin")
			fmt.Fprintf(os.Stderr, "error: failed to read password: %v\n", err)
			os.Exit(1)
		}
		password = strings.TrimRight(line, "\r\n")
	}
	if err := auth.ValidatePassword(password); err != nil {
		global.Log.WithField("func", funcName).WithField("username", username).WithError(err).Warn("invalid password")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	db := openCLI()
	defer closeCLI(db)

	var existing Models.User
	err := db.Where("username = ?", username).First(&existing).Error
	if err == nil {
		global.Log.WithField("func", funcName).WithField("username", username).Warn("user already exists")
		fmt.Fprintf(os.Stderr, "user '%s' already exists\n", username)
		os.Exit(1)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to query user")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to hash password")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	user := Models.User{
		Username:     username,
		PasswordHash: passwordHash,
	}
	if err := db.Create(&user).Error; err != nil {
		global.Log.WithField("func", funcName).WithField("username", username).WithError(err).Error("failed to create user")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", username).Info("user created")
	fmt.Printf("user '%s' created successfully\n", username)
}

func setUserBanned(rawUsername string, banned bool) {
	global.InitLogger()
	funcName := "cmd.setUserBanned"

	username := auth.NormalizeUsername(rawUsername)
	db := openCLI()
	defer closeCLI(db)

	var user Models.User
	if err := db.Where("username = ?", username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithField("username", username).Warn("user not found")
			fmt.Fprintf(os.Stderr, "user '%s' not found\n", username)
		} else {
			global.Log.WithField("func", funcName).WithField("username", username).WithError(err).Error("failed to query user")
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
		}
		os.Exit(1)
	}

	err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&user).Update("banned", banned).Error; err != nil {
			return err
		}
		if banned {
			if err := tx.Where("user_id = ?", user.ID).Delete(&Models.Session{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		global.Log.WithField("func", funcName).WithField("username", username).WithError(err).Error("failed to update user ban status")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	action := "banned"
	if !banned {
		action = "unbanned"
	}
	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", username).Info("user " + action)
	fmt.Printf("user '%s' %s successfully\n", username, action)
}

func listUsers() {
	global.InitLogger()
	funcName := "cmd.listUsers"

	db := openCLI()
	defer closeCLI(db)

	var users []Models.User
	if err := db.Order("id").Find(&users).Error; err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to list users")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	for _, user := range users {
		status := "active"
		if user.Banned {
			status = "banned"
		}
		keycloak := "-"
		if user.KeycloakSubject != nil {
			keycloak = "linked"
		}
		fmt.Printf("%d\t%s\t%s\tkeycloak:%s\n", user.ID, user.Username, status, keycloak)
	}
}

func linkUserKeycloak(rawUsername string, subject string) {
	global.InitLogger()
	funcName := "cmd.linkUserKeycloak"

	username := auth.NormalizeUsername(rawUsername)
	db := openCLI()
	defer closeCLI(db)

	var user Models.User
	if err := db.Where("username = ?", username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithField("username", username).Warn("user not found")
			fmt.Fprintf(os.Stderr, "user '%s' not found\n", username)
		} else {
			global.Log.WithField("func", funcName).WithField("username", username).WithError(err).Error("failed to query user")
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
		}
		os.Exit(1)
	}

	if err := auth.LinkKeycloakAccount(db, &user, subject); err != nil {
		global.Log.WithField("func", funcName).WithField("username", username).WithError(err).Warn("failed to link keycloak account")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", username).Info("user linked to keycloak")
	fmt.Printf("user '%s' linked to keycloak subject successfully\n", user.Username)
}

func unlinkUserKeycloak(rawUsername string) {
	global.InitLogger()
	funcName := "cmd.unlinkUserKeycloak"

	username := auth.NormalizeUsername(rawUsername)
	db := openCLI()
	defer closeCLI(db)

	var user Models.User
	if err := db.Where("username = ?", username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithField("username", username).Warn("user not found")
			fmt.Fprintf(os.Stderr, "user '%s' not found\n", username)
		} else {
			global.Log.WithField("func", funcName).WithField("username", username).WithError(err).Error("failed to query user")
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
		}
		os.Exit(1)
	}

	if err := auth.UnlinkKeycloakAccount(db, &user); err != nil {
		global.Log.WithField("func", funcName).WithField("username", username).WithError(err).Warn("failed to unlink keycloak account")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	global.Log.WithField("func", funcName).WithField("user_id", user.ID).WithField("username", username).Info("user unlinked from keycloak")
	fmt.Printf("user '%s' unlinked from keycloak successfully\n", user.Username)
}
