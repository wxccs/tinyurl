package cmd

import (
	"fmt"
	"os"

	"gorm.io/gorm"

	"github.com/wxccs/tinyurl/global"
	"github.com/wxccs/tinyurl/internal/config"
	"github.com/wxccs/tinyurl/internal/database"
)

func openCLI() *gorm.DB {
	funcName := "cmd.openCLI"

	if global.Log == nil {
		global.InitLogger()
	}

	cfg, err := config.Load()
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to load config")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	global.Config = cfg

	db, err := database.Init(&cfg.Database)
	if err != nil {
		global.Log.WithField("func", funcName).WithError(err).Error("failed to init database")
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	global.DB = db
	return db
}

func closeCLI(db *gorm.DB) {
	sqlDB, err := db.DB()
	if err == nil && sqlDB != nil {
		_ = sqlDB.Close()
	}
}
