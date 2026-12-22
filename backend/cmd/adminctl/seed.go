package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/adithya1605p/urban_pulse/internal/accounts"
	"github.com/adithya1605p/urban_pulse/internal/adapter/localfile"
	"github.com/adithya1605p/urban_pulse/internal/adapter/memory"
	"github.com/adithya1605p/urban_pulse/internal/auth"
	"github.com/adithya1605p/urban_pulse/internal/catalog"
	"github.com/adithya1605p/urban_pulse/internal/domain"
)

// seedActor is the audit actor for accounts created by this CLI.
const seedActor = "adminctl"

// seed creates one account in the local accounts file. The password is read
// without echo from a terminal (entered twice), or as one line from stdin
// with --password-stdin. It is never printed, logged or written in clear.
func seed(args []string, stdin io.Reader, out, errOut io.Writer) error {
	flags := flag.NewFlagSet("seed", flag.ContinueOnError)
	flags.SetOutput(errOut)
	accountsPath := flags.String("accounts", "", "local accounts file (keep it under .local/)")
	username := flags.String("username", "", "account username")
	role := flags.String("role", "", "ADMIN or WARD_OPERATOR")
	ward := flags.String("ward", "", "verified ward ID (WARD_OPERATOR only)")
	catalogPath := flags.String("catalog", "", "approved catalog used to verify --ward")
	passwordStdin := flags.Bool("password-stdin", false, "read the password as one line from stdin")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *accountsPath == "" || *username == "" || *role == "" {
		return fmt.Errorf("%s", usage)
	}

	verifier := func(string) bool { return false }
	if domain.Role(*role) == domain.RoleWardOperator {
		if *catalogPath == "" {
			return errors.New("WARD_OPERATOR accounts require --catalog to verify --ward")
		}
		project, err := catalog.LoadProjectFile(*catalogPath)
		if err != nil {
			return err
		}
		verifier = project.Snapshot.HasVerifiedWard
	}

	password, err := readPassword(stdin, errOut, *passwordStdin)
	if err != nil {
		return err
	}

	ctx := context.Background()
	existing, err := localfile.LoadAccounts(*accountsPath)
	if err != nil {
		return err
	}
	store := memory.NewAuthStore()
	for _, user := range existing.Users {
		if err := store.CreateUser(ctx, user); err != nil {
			return fmt.Errorf("existing account %q: %w", user.ID, err)
		}
	}
	for _, event := range existing.Audit {
		if err := store.AppendAuthAudit(ctx, event); err != nil {
			return err
		}
	}
	service, err := accounts.NewService(store, verifier, auth.DefaultArgon2Params, time.Now)
	if err != nil {
		return err
	}
	summary, err := service.Create(ctx, accounts.CreateRequest{
		Username: *username, Password: password, Role: domain.Role(*role), AssignedWardID: *ward, ActorID: seedActor,
	})
	if err != nil {
		return err
	}
	users, err := store.ListUsers(ctx, 1000)
	if err != nil {
		return err
	}
	if err := localfile.SaveAccounts(*accountsPath, localfile.Accounts{Users: users, Audit: store.AuditEvents()}); err != nil {
		return err
	}
	wardText := "none"
	if summary.AssignedWardID != "" {
		wardText = summary.AssignedWardID
	}
	_, err = fmt.Fprintf(out, "Account created: id=%s username=%s role=%s ward=%s\n", summary.ID, summary.Username, summary.Role, wardText)
	return err
}

func readPassword(stdin io.Reader, errOut io.Writer, fromStdin bool) (string, error) {
	if fromStdin {
		line, err := bufio.NewReader(io.LimitReader(stdin, auth.MaxPasswordBytes+2)).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	file, ok := stdin.(*os.File)
	if !ok || !term.IsTerminal(int(file.Fd())) {
		return "", errors.New("no terminal for a hidden password prompt; use --password-stdin")
	}
	fmt.Fprint(errOut, "Password (input hidden): ")
	first, err := term.ReadPassword(int(file.Fd()))
	fmt.Fprintln(errOut)
	if err != nil {
		return "", err
	}
	fmt.Fprint(errOut, "Repeat password: ")
	second, err := term.ReadPassword(int(file.Fd()))
	fmt.Fprintln(errOut)
	if err != nil {
		return "", err
	}
	if string(first) != string(second) {
		return "", errors.New("passwords do not match")
	}
	return string(first), nil
}
