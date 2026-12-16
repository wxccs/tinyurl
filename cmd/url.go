package cmd

import (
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

var (
	ErrShortURLNotFound = errors.New("short url not found")
	ErrOwnerNotFound    = errors.New("owner user not found")
)

var urlCmd = &cobra.Command{
	Use:   "url",
	Short: "Manage short URLs",
}

var urlBanCmd = &cobra.Command{
	Use:   "ban <code>",
	Short: "Ban a short URL by its code",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		setURLBanned(args[0], true)
	},
}

var urlUnbanCmd = &cobra.Command{
	Use:   "unban <code>",
	Short: "Unban a short URL by its code",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		setURLBanned(args[0], false)
	},
}

var urlOwnerCmd = &cobra.Command{
	Use:   "owner <code> <username|->",
	Short: "Change the owner of a short URL (- clears ownership)",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		changeURLOwner(args[0], args[1])
	},
}

func init() {
	urlCmd.AddCommand(urlBanCmd, urlUnbanCmd, urlOwnerCmd)
	rootCmd.AddCommand(urlCmd)
}

func setURLBanned(code string, banned bool) {
	global.InitLogger()
	funcName := "cmd.setURLBanned"

	db := openCLI()
	defer closeCLI(db)

	var shortURL Models.Url
	if err := db.Where("short_code = ?", code).First(&shortURL).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			global.Log.WithField("func", funcName).WithField("code", code).Warn("short code not found")
			fmt.Fprintf(os.Stderr, "short code '%s' not found\n", code)
		} else {
			global.Log.WithField("func", funcName).WithField("code", code).WithError(err).Error("failed to query short url")
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
		}
		os.Exit(1)
	}

	if err := db.Model(&shortURL).Update("banned", banned).Error; err != nil {
		global.Log.WithField("func", funcName).WithField("code", code).WithError(err).Error("failed to update short url ban status")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	action := "banned"
	if !banned {
		action = "unbanned"
	}
	global.Log.WithField("func", funcName).WithField("code", code).Info("short url " + action)
	fmt.Printf("short code '%s' %s successfully\n", code, action)
}

func updateURLOwner(db *gorm.DB, code string, owner string) (string, error) {
	var shortURL Models.Url
	if err := db.Where("short_code = ?", code).First(&shortURL).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrShortURLNotFound
		}
		return "", err
	}

	owner = strings.TrimSpace(owner)
	if owner == "" || owner == "-" {
		if err := db.Model(&shortURL).Update("user_id", nil).Error; err != nil {
			return "", err
		}
		return "", nil
	}

	username := auth.NormalizeUsername(owner)
	var user Models.User
	if err := db.Where("username = ?", username).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrOwnerNotFound
		}
		return "", err
	}

	if err := db.Model(&shortURL).Update("user_id", user.ID).Error; err != nil {
		return "", err
	}
	return user.Username, nil
}

func changeURLOwner(code string, rawOwner string) {
	global.InitLogger()
	funcName := "cmd.changeURLOwner"

	db := openCLI()
	defer closeCLI(db)

	owner, err := updateURLOwner(db, code, rawOwner)
	if err != nil {
		switch {
		case errors.Is(err, ErrShortURLNotFound):
			global.Log.WithField("func", funcName).WithField("code", code).Warn("short code not found")
			fmt.Fprintf(os.Stderr, "short code '%s' not found\n", code)
		case errors.Is(err, ErrOwnerNotFound):
			global.Log.WithField("func", funcName).WithField("owner", rawOwner).Warn("owner user not found")
			fmt.Fprintf(os.Stderr, "user '%s' not found\n", auth.NormalizeUsername(rawOwner))
		default:
			global.Log.WithField("func", funcName).WithField("code", code).WithError(err).Error("failed to update short url owner")
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
		}
		os.Exit(1)
	}

	if owner == "" {
		global.Log.WithField("func", funcName).WithField("code", code).Info("short url ownership cleared")
		fmt.Printf("short code '%s' ownership cleared successfully\n", code)
		return
	}

	global.Log.WithField("func", funcName).WithField("code", code).WithField("owner", owner).Info("short url owner updated")
	fmt.Printf("short code '%s' ownership changed to '%s' successfully\n", code, owner)
}
