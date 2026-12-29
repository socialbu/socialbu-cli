package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func exactPositiveIDArg(name string) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if err := cobra.ExactArgs(1)(cmd, args); err != nil {
			return err
		}
		id, err := strconv.Atoi(args[0])
		if err != nil || id <= 0 {
			return fmt.Errorf("%s must be a positive integer", name)
		}
		return nil
	}
}

func validateDateRange(start, end string) error {
	if strings.TrimSpace(start) == "" || strings.TrimSpace(end) == "" {
		return fmt.Errorf("--start and --end are required")
	}
	return validateDateBounds(start, end)
}

func validateDateBounds(start, end string) error {
	if start != "" {
		if _, err := time.Parse(time.DateOnly, start); err != nil {
			return fmt.Errorf("--start must use YYYY-MM-DD")
		}
	}
	if end != "" {
		if _, err := time.Parse(time.DateOnly, end); err != nil {
			return fmt.Errorf("--end must use YYYY-MM-DD")
		}
		if end < start {
			return fmt.Errorf("--end cannot be before --start")
		}
	}
	return nil
}

func validateOptionalDateRange(start, end string) error {
	if start == "" && end == "" {
		return nil
	}
	if start == "" || end == "" {
		return fmt.Errorf("--from and --to must be used together")
	}
	startDate, err := time.Parse("2006-01-02", start)
	if err != nil {
		return fmt.Errorf("--from must use YYYY-MM-DD")
	}
	endDate, err := time.Parse("2006-01-02", end)
	if err != nil {
		return fmt.Errorf("--to must use YYYY-MM-DD")
	}
	if endDate.Before(startDate) {
		return fmt.Errorf("--to cannot be before --from")
	}
	return nil
}

func publishTime(value, zone string, draft bool, now time.Time) (string, error) {
	const formats = "YYYY-MM-DD HH:MM:SS, YYYY-MM-DDTHH:MM:SS, RFC 3339 with Z or ±HH:MM, or now (drafts only)"
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return "", fmt.Errorf("invalid --timezone: %w", err)
	}
	var at time.Time
	if value == "now" || (draft && value == "") {
		at = now
	} else if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		if zone != "" {
			return "", fmt.Errorf("--timezone cannot be combined with an explicit --publish-at offset")
		}
		at = parsed
	} else {
		at, err = time.ParseInLocation(time.DateTime, strings.Replace(value, "T", " ", 1), loc)
		if err != nil || len(value) != len(time.DateTime) {
			return "", fmt.Errorf("--publish-at must use %s", formats)
		}
	}
	at = at.UTC().Truncate(time.Second)
	if !draft && !at.After(now) {
		return "", fmt.Errorf("--publish-at must be in the future unless --draft is set (use %s)", formats)
	}
	return at.Format(time.DateTime), nil
}

func validateChoice(value, flag string, choices ...string) error {
	for _, choice := range choices {
		if value == choice {
			return nil
		}
	}
	return fmt.Errorf("%s must be one of: %s", flag, strings.Join(choices, ", "))
}

func validatePositiveInts(values []int, flag string) error {
	for _, value := range values {
		if value <= 0 {
			return fmt.Errorf("%s values must be positive integers", flag)
		}
	}
	return nil
}
