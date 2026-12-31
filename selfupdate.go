package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/m1ngsama/automa/internal/update"
)

func selfUpdate(ctx context.Context, args []string, yes bool) error {
	check := len(args) == 1 && args[0] == "--check"
	if len(args) != 0 && !check {
		return errors.New("usage: automa self-update [--check]")
	}
	current := strings.TrimSpace(version)
	release, err := update.Latest(ctx, http.DefaultClient, current)
	if err != nil {
		return err
	}
	fmt.Printf("Installed v%s, latest v%s\n", current, release.Version)
	if !release.Newer {
		return nil
	}
	fmt.Println(release.URL)
	if check {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" || exe != filepath.Join(home, ".local", "bin", "automa") {
		return fmt.Errorf("cannot replace %s. Use your original install method (brew upgrade m1ngsama/automa/automa, scoop update automa or the ZIP above)", exe)
	}
	fmt.Println("Replace", exe)
	if !yes {
		if !interactive() {
			return errors.New("confirmation requires a terminal. Review automa self-update --check and use --yes to proceed")
		}
		if err := confirm("Download, verify and install this release?", true); err != nil {
			return err
		}
	}
	if err := release.Install(ctx, http.DefaultClient, exe); err != nil {
		return err
	}
	fmt.Println("Installed automa v" + release.Version)
	return nil
}
