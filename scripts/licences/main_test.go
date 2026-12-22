package main

import (
	"context"
	"strings"
	"testing"
)

// Fails when a dependency is added whose licence is not allowed.
func TestEveryLinkedModuleMayBeShipped(t *testing.T) {
	notices, problems, err := generate(context.Background(), "../..")
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Fatalf("not allowed:\n%s", strings.Join(problems, "\n"))
	}
	for _, want := range []string{"Go standard library", "github.com/jackc/pgx", "Apache License"} {
		if !strings.Contains(string(notices), want) {
			t.Errorf("the notices lack %q", want)
		}
	}
}

func TestCopyleftAndUnknownLicencesAreRefused(t *testing.T) {
	for name, text := range map[string]string{
		"gpl":     "GNU GENERAL PUBLIC LICENSE Version 3",
		"lgpl":    "GNU LESSER GENERAL PUBLIC LICENSE Version 3",
		"unknown": "All rights reserved.",
	} {
		if check(classify(text)) == "" {
			t.Errorf("%s was accepted", name)
		}
	}
	if why := check(classify("Permission is hereby granted, free of charge, to any person")); why != "" {
		t.Errorf("MIT refused: %s", why)
	}
}
