package github

import "time"

type date struct {
	year  int
	month int
	day   int
}

func newDate(year, month, day int) date {
	return date{
		year:  year,
		month: month,
		day:   day,
	}
}

type Vacation struct {
	startDate, endDate date
}

// GetStart returns a time corresponding to the beginning of the start date in the given timezone.
func (v Vacation) GetStart(timezone *time.Location) time.Time {
	if timezone == nil {
		timezone = usPacific
	}
	return time.Date(v.startDate.year, time.Month(v.startDate.month), v.startDate.day, 0, 0, 0, 0, timezone)
}

// GetEnd returns a time corresponding to the end of the end date in the given timezone
func (v Vacation) GetEnd(timezone *time.Location) time.Time {
	if timezone == nil {
		timezone = usPacific
	}
	return time.Date(v.endDate.year, time.Month(v.endDate.month), v.endDate.day, 0, 0, 0, 0, timezone).AddDate(0, 0, 1).Add(-1 * time.Millisecond)
}

type ReviewerConfig struct {
	// timezone controls the timezone for vacation start / end dates. Default: US/Pacific.
	timezone *time.Location

	// vacations allows specifying times when new reviews should not be requested of the reviewer.
	// Existing PRs will still have reviews re-requested.
	// Both startDate and endDate are inclusive.
	// Example: taking vacation from 2024-03-28 to 2024-04-02.
	// {
	// 	 vacations:        []Vacation{
	//     startDate: newDate(2024, 3, 28),
	// 	   endDate:   newDate(2024, 4, 2),
	//   },
	// },
	vacations []Vacation
}

var (
	usPacific, _ = time.LoadLocation("US/Pacific")
	usCentral, _ = time.LoadLocation("US/Central")
	usEastern, _ = time.LoadLocation("US/Eastern")
	london, _    = time.LoadLocation("Europe/London")

	// This is for the random-assignee rotation.
	reviewerRotation = map[string]ReviewerConfig{
		"c2thorn": {
			vacations: []Vacation{
				{
					startDate: newDate(2025, 12, 3),
					endDate:   newDate(2025, 12, 15),
				},
				{
					startDate: newDate(2026, 4, 19),
					endDate:   newDate(2026, 4, 26),
				},
				{
					startDate: newDate(2026, 7, 10),
					endDate:   newDate(2026, 7, 17),
				},
				{
					startDate: newDate(2026, 9, 17),
					endDate:   newDate(2026, 9, 23),
				},
				{
					startDate: newDate(2026, 11, 7),
					endDate:   newDate(2026, 11, 15),
				},
				{
					startDate: newDate(2026, 12, 10),
					endDate:   newDate(2026, 12, 14),
				},
			},
		},
		"melinath": {
			vacations: []Vacation{
				{
					startDate: newDate(2026, 12, 19),
					endDate:   newDate(2027, 1, 3),
				},
			},
		},
		"rileykarson": {
			vacations: []Vacation{
				{
					startDate: newDate(2025, 2, 25),
					endDate:   newDate(2025, 3, 10),
				},
				{
					startDate: newDate(2025, 11, 11),
					endDate:   newDate(2025, 11, 24),
				},
				{
					startDate: newDate(2026, 04, 14),
					endDate:   newDate(2026, 04, 19),
				},
				{
					startDate: newDate(2026, 05, 14),
					endDate:   newDate(2026, 05, 25),
				},
				{
					startDate: newDate(2026, 06, 01),
					endDate:   newDate(2026, 06, 12),
				},
				{
					startDate: newDate(2026, 06, 29),
					endDate:   newDate(2026, 07, 06),
				},
				{
					startDate: newDate(2026, 11, 21),
					endDate:   newDate(2026, 11, 29),
				},
			},
		},
		"roaks3": {
			vacations: []Vacation{
				{
					startDate: newDate(2026, 5, 7),
					endDate:   newDate(2026, 5, 11),
				},
				{
					startDate: newDate(2026, 7, 5),
					endDate:   newDate(2026, 8, 17),
				},
				{
					startDate: newDate(2026, 10, 8),
					endDate:   newDate(2026, 11, 8),
				},
				{
					startDate: newDate(2026, 12, 23),
					endDate:   newDate(2027, 1, 3),
				},
			},
		},
		"ScottSuarez": {
			vacations: []Vacation{
				{
					startDate: newDate(2026, 9, 14),
					endDate:   newDate(2027, 2, 1),
				},
			},
		},
		"SirGitsalot": {
			vacations: []Vacation{
				{
					startDate: newDate(2026, 11, 2),
					endDate:   newDate(2026, 11, 9),
				},
			},
		},
		"slevenick": {
			vacations: []Vacation{
				{
					startDate: newDate(2026, 11, 21),
					endDate:   newDate(2026, 11, 29),
				},
			},
		},
	}

	// This is for partners or new team members who are onboarding
	trustedContributors = map[string]struct{}{
		"BBBmau":            {},
		"malhotrasagar2212": {},
		"bbasata":           {},
		"tavasyag":          {},
		"NA2047":            {},
		"ShuaiXia-GCP":      {},
	}
)
