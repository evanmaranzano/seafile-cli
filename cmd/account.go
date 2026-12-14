package cmd

import (
	"context"
	"fmt"

	"github.com/evanmaranzano/seafile-cli/internal/cli"
)

func init() {
	Register(&Command{
		Domain:  "account",
		Name:    "info",
		Usage:   "account info",
		Summary: "Show the signed-in account",
		Risk:    RiskRead,
		Run:     runAccountInfo,
	})
	Register(&Command{
		Domain:  "account",
		Name:    "quota",
		Usage:   "account quota",
		Summary: "Show storage usage against the account quota",
		Risk:    RiskRead,
		Run:     runAccountQuota,
	})
}

func quotaAmount(n int64) string {
	if n < 0 {
		// Seafile reports -2 for an account without a storage limit.
		return "unlimited"
	}
	return cli.Bytes(n)
}

func runAccountInfo(c *Context) error {
	if len(c.Args) != 0 {
		return Usagef("usage: account info")
	}
	acct, err := c.API.AccountInfo(context.Background())
	if err != nil {
		return err
	}
	if acct == nil {
		return fmt.Errorf("empty account response")
	}
	rows := [][]string{
		{"EMAIL", acct.Email},
		{"NAME", acct.Name},
		{"USAGE", cli.Bytes(acct.Usage)},
		{"TOTAL", quotaAmount(acct.Total)},
		{"INSTITUTION", acct.Institution},
	}
	return emitC(c, acct, []string{"FIELD", "VALUE"}, rows)
}

func runAccountQuota(c *Context) error {
	if len(c.Args) != 0 {
		return Usagef("usage: account quota")
	}
	quota, err := c.API.Quota(context.Background())
	if err != nil {
		return err
	}
	if quota == nil {
		return fmt.Errorf("empty quota response")
	}
	// The table stays at usage and total; a percentage adds no value for a
	// short human glance and cannot be computed without a storage limit.
	rows := [][]string{{cli.Bytes(quota.Usage), quotaAmount(quota.Total)}}
	return emitC(c, quota, []string{"USAGE", "TOTAL"}, rows)
}
