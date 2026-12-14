package cmd

import (
	"context"
	"strings"
	"testing"

	"github.com/evanmaranzano/seafile-cli/internal/model"
)

func TestAccountInfo(t *testing.T) {
	f := &fakeC{
		accountInfoFn: func(context.Context) (*model.Account, error) {
			return &model.Account{
				Email: "alice@example.com", Name: "Alice",
				Usage: 1536, Total: 1048576, Institution: "Ops",
			}, nil
		},
	}
	out, err := cTestRun(t, "account", "info", f, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{"EMAIL", "alice@example.com", "Alice", "1.5 KB", "1.0 MB", "Ops"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestAccountQuota(t *testing.T) {
	f := &fakeC{
		quotaFn: func(context.Context) (*model.Quota, error) {
			return &model.Quota{Usage: 512, Total: 2048}, nil
		},
	}
	out, err := cTestRun(t, "account", "quota", f, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{"USAGE", "TOTAL", "512 B", "2.0 KB"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "USED") || strings.Contains(out, "25.0%") {
		t.Errorf("quota table should have only usage and total:\n%s", out)
	}
}

func TestAccountQuotaUnlimited(t *testing.T) {
	f := &fakeC{
		quotaFn: func(context.Context) (*model.Quota, error) {
			return &model.Quota{Usage: 512, Total: -2}, nil
		},
	}
	out, err := cTestRun(t, "account", "quota", f, nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{"USAGE", "TOTAL", "512 B", "unlimited"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "USED") {
		t.Errorf("unlimited quota table should have no USED column:\n%s", out)
	}
}

func TestAccountQuotaJSON(t *testing.T) {
	f := &fakeC{
		quotaFn: func(context.Context) (*model.Quota, error) {
			return &model.Quota{Usage: 512, Total: 2048}, nil
		},
	}
	out, err := cTestRunWith(t, "account", "quota", f, true, "", nil)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	for _, want := range []string{`"usage": 512`, `"total": 2048`} {
		if !strings.Contains(out, want) {
			t.Errorf("JSON output missing %q:\n%s", want, out)
		}
	}
}

func TestAccountUsage(t *testing.T) {
	_, err := cTestRun(t, "account", "info", &fakeC{}, nil, "extra")
	cRequireUsage(t, err)
	_, err = cTestRun(t, "account", "quota", &fakeC{}, nil, "extra")
	cRequireUsage(t, err)
}

func TestCDomainRegistration(t *testing.T) {
	cases := []struct {
		domain string
		name   string
		risk   Risk
		flags  []string
	}{
		{"search", "search", RiskRead, []string{"repo"}},
		{"share", "create", RiskWrite, []string{"expire-days", "share-code", "no-download", "upload"}},
		{"share", "list", RiskRead, nil},
		{"share", "rm", RiskWrite, nil},
		{"share", "open", RiskRead, nil},
		{"star", "add", RiskWrite, nil},
		{"star", "rm", RiskWrite, nil},
		{"star", "list", RiskRead, nil},
		{"history", "list", RiskRead, nil},
		{"trash", "list", RiskRead, nil},
		{"trash", "restore", RiskWrite, nil},
		{"trash", "clean", RiskHighWrite, nil},
		{"account", "info", RiskRead, nil},
		{"account", "quota", RiskRead, nil},
	}
	for _, tc := range cases {
		cmd := cTestCommand(t, tc.domain, tc.name)
		if cmd.Risk != tc.risk {
			t.Errorf("%s %s risk = %v, want %v", tc.domain, tc.name, cmd.Risk, tc.risk)
		}
		if cmd.Usage == "" || cmd.Summary == "" || cmd.Run == nil {
			t.Errorf("%s %s is missing usage, summary or run", tc.domain, tc.name)
		}
		got := make(map[string]bool, len(cmd.Flags))
		for _, fl := range cmd.Flags {
			got[fl.Name] = true
		}
		if len(got) != len(tc.flags) {
			t.Errorf("%s %s flags = %v, want %v", tc.domain, tc.name, got, tc.flags)
		}
		for _, name := range tc.flags {
			if !got[name] {
				t.Errorf("%s %s is missing flag %q", tc.domain, tc.name, name)
			}
		}
	}
}
