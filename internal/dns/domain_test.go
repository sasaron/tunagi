package dns

import (
	"context"
	"strings"
	"testing"
)

type domains []string

func (d domains) DNSDomains(context.Context) ([]string, error) { return d, nil }

func recorder(calls *[]string) Sudo {
	return func(_ context.Context, args ...string) error {
		*calls = append(*calls, strings.Join(args, " "))
		return nil
	}
}

func TestRegisterOnlyWhenMissing(t *testing.T) {
	var calls []string
	changed, err := Register(t.Context(), domains{"other.internal"}, "tunagi.internal", recorder(&calls))
	if err != nil || !changed || len(calls) != 1 || calls[0] != "container system dns create tunagi.internal" {
		t.Fatalf("changed %v err %v calls %v", changed, err, calls)
	}
	calls = nil
	changed, err = Register(t.Context(), domains{"tunagi.internal"}, "tunagi.internal", recorder(&calls))
	if err != nil || changed || len(calls) != 0 {
		t.Fatalf("registered twice: changed %v err %v calls %v", changed, err, calls)
	}
}

func TestUnregisterOnlyWhenPresent(t *testing.T) {
	var calls []string
	changed, err := Unregister(t.Context(), domains{}, "tunagi.internal", recorder(&calls))
	if err != nil || changed || len(calls) != 0 {
		t.Fatalf("changed %v err %v calls %v", changed, err, calls)
	}
	changed, err = Unregister(t.Context(), domains{"tunagi.internal"}, "tunagi.internal", recorder(&calls))
	if err != nil || !changed || calls[0] != "container system dns delete tunagi.internal" {
		t.Fatalf("changed %v err %v calls %v", changed, err, calls)
	}
}
